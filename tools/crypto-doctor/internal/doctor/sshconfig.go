package doctor

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// sshKex is what the local ssh offers: its built-in default key exchanges in
// preference order (ssh -F none -G, which reads no file and connects nowhere)
// and every key exchange it supports (ssh -Q kex, in no particular order).
// The server takes the first algorithm of the client's list that it also
// supports, so what matters is whether the first one is a hybrid.
type sshKex struct {
	defaults  []string // nil when ssh is not available
	supported []string
}

func readKex(ctx context.Context, in host.Inspector) sshKex {
	var k sshKex
	if out, err := in.Run(ctx, host.SSHDefaultKex); err == nil {
		for _, line := range strings.Split(out, "\n") {
			if v, ok := strings.CutPrefix(strings.TrimSpace(line), "kexalgorithms "); ok {
				k.defaults = strings.Split(strings.TrimSpace(v), ",")
			}
		}
	}
	if out, err := in.Run(ctx, host.SSHQueryKex); err == nil {
		k.supported = strings.Fields(out)
	}
	return k
}

// bestHybrid is the hybrid to recommend: the one OpenSSH uses by default
// since 10.0 if this ssh has it, otherwise the older sntrup761 one.
func (k sshKex) bestHybrid() string {
	for _, want := range []string{"mlkem768x25519-sha256", "sntrup761x25519-sha512", "sntrup761x25519-sha512@openssh.com"} {
		if slices.Contains(k.supported, want) {
			return want
		}
	}
	return ""
}

func matchesAny(patterns []string, name string) bool {
	for _, p := range patterns {
		if ok, _ := path.Match(strings.TrimSpace(p), name); ok {
			return true
		}
	}
	return false
}

// effective is the list ssh offers for a KexAlgorithms value: + appends to the
// defaults, ^ puts its algorithms first, - removes those its patterns match,
// and any other value replaces the defaults.
func effective(value string, defaults []string) []string {
	value = strings.TrimSpace(value)
	if value == "" {
		return defaults
	}
	items := strings.Split(value[1:], ",")
	switch value[0] {
	case '+':
		out := slices.Clone(defaults)
		for _, a := range items {
			if a = strings.TrimSpace(a); !slices.Contains(out, a) {
				out = append(out, a)
			}
		}
		return out
	case '^':
		var out []string
		for _, a := range items {
			out = append(out, strings.TrimSpace(a))
		}
		for _, d := range defaults {
			if !slices.Contains(out, d) {
				out = append(out, d)
			}
		}
		return out
	case '-':
		var out []string
		for _, d := range defaults {
			if !matchesAny(items, d) {
				out = append(out, d)
			}
		}
		return out
	}
	var out []string
	for _, a := range strings.Split(value, ",") {
		out = append(out, strings.TrimSpace(a))
	}
	return out
}

// maxIncludeDepth is how deep Include is followed; ssh itself stops at 16.
const maxIncludeDepth = 8

// cfgLine is one setting line and the file it came from, or the edge of a file.
type cfgLine struct {
	key, value, file string
	edge             edge
}

type edge int

const (
	fileStart edge = iota + 1
	fileEnd
)

const blanks = " \t"

// splitLine splits a setting line as ssh does (strdelim and argv_split in
// OpenSSH's misc.c): the keyword, blanks or one =, and the arguments. It is not
// whole when nothing follows the keyword or a quote stays open.
func splitLine(line string) (key string, args []string, whole bool) {
	end := strings.IndexAny(line, blanks+"=")
	if end < 0 {
		end = len(line)
	}
	key = strings.ToLower(strings.Trim(line[:end], `"`))
	rest := strings.TrimLeft(strings.TrimPrefix(strings.TrimLeft(line[end:], blanks), "="), blanks)
	whole = rest != ""
	for rest != "" && rest[0] != '#' {
		var arg string
		arg, rest, whole = cutArg(rest)
		args = append(args, arg)
		rest = strings.TrimLeft(rest, blanks)
	}
	return key, args, whole
}

// cutArg takes the first argument off s and removes its quotes. A backslash
// escapes a quote, a backslash and, outside quotes, a space. It is not whole
// when a quote stays open.
func cutArg(s string) (arg, rest string, whole bool) {
	var b strings.Builder
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c, escapable := s[i], `'"\`
		if quote == 0 {
			escapable += " "
		}
		switch {
		case c == '\\' && i+1 < len(s) && strings.IndexByte(escapable, s[i+1]) >= 0:
			i++
			b.WriteByte(s[i])
		case quote == 0 && strings.IndexByte(blanks, c) >= 0:
			return b.String(), s[i:], true
		case quote == 0 && (c == '"' || c == '\''):
			quote = c
		case quote != 0 && c == quote:
			quote = 0
		default:
			b.WriteByte(c)
		}
	}
	return b.String(), "", quote == 0
}

// configReader reads the ssh_config files the way ssh does, splicing each
// Include in place. It reads only; what it cannot read is recorded, with the
// position in the stream, so a later verdict knows whether it mattered.
type configReader struct {
	in    host.Inspector
	lines []cfgLine
	// unread[i] is why something was not read just before lines[i].
	unread  map[int][]string
	refused string   // the line at which ssh stops, and so does the reading
	known   []string // the key exchanges ssh supports; nil when that is not known
}

// takesNone is a criterion of Match for which "" is a value: no tag, no command.
var takesNone = regexp.MustCompile(`(?i)^!?(tagged|command)$`)

// refuses reports a line at which ssh stops with an error, also in a block for
// another host. It knows only these refusals: ssh stops at other lines too, such
// as one with a keyword that it does not know.
func (r *configReader) refuses(key string, args []string, whole bool) bool {
	switch key {
	case "host", "include":
		return !whole || slices.Contains(args, "")
	case "match":
		for i, arg := range args {
			if arg == "" && (i == 0 || !takesNone.MatchString(args[i-1])) {
				return true
			}
		}
	case "kexalgorithms":
		return !whole || len(args) != 1 || !r.takesKex(args[0])
	}
	return !whole
}

// takesKex follows OpenSSH: a list that only removes holds patterns, which are
// not checked, and an empty name ends any other list.
func (r *configReader) takesKex(list string) bool {
	if strings.HasPrefix(list, "-") {
		return true
	}
	if strings.HasPrefix(list, "+") || strings.HasPrefix(list, "^") {
		list = list[1:]
	}
	for _, name := range strings.Split(list, ",") {
		if name == "" {
			break
		}
		if r.known != nil && !slices.Contains(r.known, name) {
			return false
		}
	}
	return list != ""
}

func (r *configReader) skip(why string) {
	r.unread[len(r.lines)] = append(r.unread[len(r.lines)], why)
}

// splice reads one file between its edges: a Host or Match block of a file
// ends with that file.
func (r *configReader) splice(file, base string, depth int) {
	r.lines = append(r.lines, cfgLine{edge: fileStart})
	r.read(file, base, depth)
	r.lines = append(r.lines, cfgLine{edge: fileEnd})
}

func (r *configReader) read(file, base string, depth int) {
	where := tilde(r.in.Home(), file)
	if depth > maxIncludeDepth {
		r.skip(where + fmt.Sprintf(" (Include nested more than %d deep)", maxIncludeDepth))
		return
	}
	b, err := r.in.ReadHead(file, host.MaxHead)
	if errors.Is(err, host.ErrNotFound) {
		return
	}
	if err != nil {
		r.skip(where + " (" + reason(err) + ")")
		return
	}
	lines := strings.Split(string(b), "\n")
	if len(b) >= host.MaxHead {
		lines = lines[:len(lines)-1] // it may be cut
	}
	for i, line := range lines {
		if r.refused != "" {
			return
		}
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, args, whole := splitLine(line)
		if r.refuses(key, args, whole) {
			r.refused = fmt.Sprintf("line %d of %s", i+1, where)
			return
		}
		if key == "include" {
			for _, pattern := range args {
				r.include(pattern, base, depth)
			}
			continue
		}
		r.lines = append(r.lines, cfgLine{key: key, value: strings.Join(args, " "), file: file})
	}
	if len(b) >= host.MaxHead {
		r.skip(fmt.Sprintf("%s after its first %d KiB", where, host.MaxHead>>10))
	}
}

// include resolves one Include pattern: ~/ is the home, a relative path is
// under base (~/.ssh for the user's file, the system file's directory for
// the system's), and a wildcard is matched in the last element only.
func (r *configReader) include(pattern, base string, depth int) {
	full := strings.ReplaceAll(pattern, `\`, "/")
	switch {
	case strings.HasPrefix(full, "~/"):
		full = path.Join(r.in.Home(), full[2:])
	case strings.HasPrefix(full, "/"), len(full) > 2 && full[1] == ':':
	default:
		full = path.Join(base, full)
	}
	dir, name := path.Split(full)
	if strings.ContainsAny(dir, "*?[") {
		r.skip("Include " + pattern + " (a wildcard in a directory)")
		return
	}
	if !strings.ContainsAny(name, "*?[") {
		r.splice(full, base, depth+1)
		return
	}
	names, err := r.in.ReadDir(path.Clean(dir))
	if errors.Is(err, host.ErrNotFound) {
		return // ssh ignores an Include that matches nothing
	}
	if err != nil {
		r.skip("Include " + pattern + " (" + reason(err) + ")")
		return
	}
	for _, n := range names {
		// Like ssh's glob: a wildcard does not match a leading dot, and a
		// directory is not a config file.
		if strings.HasSuffix(n, "/") || (strings.HasPrefix(n, ".") && !strings.HasPrefix(name, ".")) {
			continue
		}
		if ok, _ := path.Match(name, n); ok {
			r.splice(path.Join(dir, n), base, depth+1)
		}
	}
}

// sshConfig is what ssh would take for KexAlgorithms: the first value it
// finds for every host, where it came from, what was not read before it, and
// the host-specific values that take effect. With a refused line it takes none.
type sshConfig struct {
	refused     string
	hasGlobal   bool
	value, from string
	unread      []string
	specific    []string
}

// block is the hosts that a setting is for.
type block struct {
	label string // the Host and Match lines that all have to match; "" is every host
	set   bool   // KexAlgorithms has a value for them
}

// within is the block that a Host or Match line opens in a file whose Include
// stands in outer: it can only narrow outer, and "Host *" and "Match all" do
// not.
func (l cfgLine) within(outer *block) *block {
	label, everyHost := "Host "+l.value, l.value == "*"
	if l.key == "match" {
		label, everyHost = "Match "+l.value, strings.EqualFold(l.value, "all")
	}
	if everyHost {
		return outer
	}
	if outer.label != "" {
		label = outer.label + " and " + label
	}
	return &block{label: label, set: outer.set}
}

func judgeLines(r *configReader) sshConfig {
	c := sshConfig{refused: r.refused}
	// around is the blocks in which the files being read stand, innermost last.
	around := []*block{{}}
	cur := around[0]
	for i := 0; i <= len(r.lines); i++ {
		if !c.hasGlobal {
			c.unread = append(c.unread, r.unread[i]...)
		}
		if i == len(r.lines) {
			break
		}
		l := r.lines[i]
		last := len(around) - 1
		switch {
		case l.edge == fileStart:
			around = append(around, cur)
		case l.edge == fileEnd:
			cur, around = around[last], around[:last]
		case l.key == "host", l.key == "match":
			cur = l.within(around[last])
		case l.key != "kexalgorithms", c.hasGlobal, cur.set:
			// Not a key exchange, or ssh already has a value: it takes no effect.
		case cur.label == "":
			c.hasGlobal, c.value, c.from = true, l.value, l.file
		default:
			cur.set = true
			c.specific = append(c.specific, cur.label+": KexAlgorithms "+l.value)
		}
	}
	return c
}

// sshConfigFindings judges the key exchange ssh offers first, from the user's
// file, the system file and their Includes, in the order ssh reads them. The
// verdict is on ~/.ssh/config, the file the operator writes to fix it, and it
// is given even when that file does not exist.
func sshConfigFindings(in host.Inspector, k sshKex) []Finding {
	user := path.Join(in.Home(), ".ssh", "config")
	system := in.SystemSSHConfig()
	r := &configReader{in: in, unread: map[int][]string{}, known: k.supported}
	r.splice(user, path.Join(in.Home(), ".ssh"), 0)
	if system == "" {
		r.skip("the system ssh_config (its location is not known here)")
	} else {
		r.splice(system, path.Dir(system), 0)
	}
	c := judgeLines(r)
	out := []Finding{judge(tilde(in.Home(), user), c, k, in.Home())}
	if len(c.specific) > 0 {
		out = append(out, Finding{"INFO", "crypto-ssh-config", tilde(in.Home(), user) + ": " + strings.Join(c.specific, "; ") + ". These apply to those hosts only; check that each one still needs it."})
	}
	return out
}

func judge(where string, c sshConfig, k sshKex, home string) Finding {
	if k.defaults == nil {
		return Finding{"INFO", "crypto-ssh-config", where + ": ssh is not available here, so the key exchange it would offer is not assessed."}
	}
	if c.refused != "" {
		return Finding{"INFO", "crypto-ssh-config", where + ": ssh refuses " + c.refused + " and does not start with this configuration, so the key exchange is not checked."}
	}
	offered, setting := k.defaults, "the built-in default list"
	if c.hasGlobal {
		offered = effective(c.value, k.defaults)
		setting = "`KexAlgorithms " + c.value + "` in " + tilde(home, c.from)
	}
	first := ""
	if len(offered) > 0 {
		first = offered[0]
	}
	// ADR-0066 D2: what is not checked is never OK, nor a WARN that may be wrong.
	if len(c.unread) > 0 {
		return Finding{"INFO", "crypto-ssh-config", where + ": with " + setting + " ssh would offer " + first + " first, but " + strings.Join(c.unread, ", ") + " was not read before it, so the setting in effect is not checked."}
	}
	if isPostQuantum(first) {
		return Finding{"OK", "crypto-ssh-config", where + ": ssh offers " + first + " first (" + setting + "): a post-quantum hybrid key exchange."}
	}
	best := k.bestHybrid()
	if best == "" {
		return Finding{"INFO", "crypto-ssh-config", where + ": ssh offers " + first + " first and this ssh has no post-quantum hybrid key exchange: update OpenSSH (9.0 and later use one by default). The key exchange is what harvest now, decrypt later records."}
	}
	fix := "add `KexAlgorithms ^" + best + "` at the top of ~/.ssh/config, above every Include and Host line"
	if c.hasGlobal && strings.HasSuffix(c.from, "/.ssh/config") {
		fix = "change that line so that " + best + " comes first"
	}
	return Finding{"WARN", "crypto-ssh-config", where + ": ssh offers " + first + " first (" + setting + "), not a post-quantum hybrid; " + fix + ". The key exchange is what harvest now, decrypt later records."}
}

// reason is the kind of a read error without its path: a path in an error
// is the OS's absolute one, and output names files by ~ only.
func reason(err error) string {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}
