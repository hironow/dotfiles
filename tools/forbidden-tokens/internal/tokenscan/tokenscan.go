// Package tokenscan finds locally declared tokens in what is about to become
// public: a private project's id, number, billing account or domain. It names
// only the place, because its report can end up in a public log: never the
// matched text, which token of the list it is, or how long the list is.
package tokenscan

import (
	"bytes"
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Accepts says whether there is such a mode, and whether it takes that many
// files.
func Accepts(mode string, files int) bool {
	switch mode {
	case "staged", "branch", "tree":
		return files == 0
	case "commit-msg":
		return files == 1
	case "file":
		return files > 0
	}
	return false
}

// Tokens is the list, in lower case.
type Tokens []string

// ParseTokens reads one token per line; # starts a comment line. The byte order
// mark that some editors put first is no part of the list.
func ParseTokens(text string) Tokens {
	var out Tokens
	for line := range strings.Lines(strings.TrimPrefix(text, "\uFEFF")) {
		token := strings.ToLower(strings.TrimSpace(line))
		if token != "" && !strings.HasPrefix(token, "#") && !slices.Contains(out, token) {
			out = append(out, token)
		}
	}
	return out
}

// Settings is what the environment says about the list.
type Settings struct {
	File      string // $DOTFILES_FORBIDDEN_TOKENS
	Text      string // $DOTFILES_FORBIDDEN_TOKENS_TEXT
	HasText   bool   // that variable is set, perhaps to nothing
	XDGConfig string
	Home      string
}

// Source is a place where the list may be: a file, or without a Path the Text
// itself. A message shows the Name only, since the value of a variable can be
// the list, also of the wrong variable.
type Source struct{ Name, Path, Text string }

// Sources is where the list may be, best first. The list stays outside the
// repository: to track it would publish what it protects.
func Sources(s Settings) []Source {
	const file = "/dotfiles/forbidden-tokens"
	switch {
	case s.File != "":
		return []Source{{Name: "$DOTFILES_FORBIDDEN_TOKENS", Path: s.File}}
	case s.HasText:
		return []Source{{Name: "$DOTFILES_FORBIDDEN_TOKENS_TEXT", Text: s.Text}}
	}
	out := []Source{{Name: "~/.config" + file, Path: s.Home + "/.config" + file}}
	if s.XDGConfig != "" {
		out = append([]Source{{Name: "$XDG_CONFIG_HOME" + file, Path: s.XDGConfig + file}}, out...)
	}
	return out
}

// PermissionWarning is what to say when others can read the list. Windows has
// no such mode.
func PermissionWarning(goos, list string, mode uint32) string {
	if goos == "windows" || mode&0o077 == 0 {
		return ""
	}
	return fmt.Sprintf("warning: %s is mode %04o; the forbidden-token list should be 0600 (it holds the very strings it protects).", list, mode)
}

// Gate is what a caller requires of the list. Without it, a list that moved
// would turn the scan into one that finds nothing and says OK.
type Gate struct {
	RequireList bool
	MinTokens   int
}

// Refusal is why the gate stops the scan, or "". The source is the name of the
// one that was read, or "" when there was none.
func (g Gate) Refusal(source string, tokens Tokens) string {
	switch {
	case !g.RequireList && len(tokens) >= g.MinTokens:
		return ""
	case source == "":
		return "there is no list of forbidden tokens. Set $DOTFILES_FORBIDDEN_TOKENS to the path of the list, or $DOTFILES_FORBIDDEN_TOKENS_TEXT to its text, or put it at ~/.config/dotfiles/forbidden-tokens."
	case len(tokens) == 0:
		return fmt.Sprintf("the list of forbidden tokens is empty (%s). It needs one token per line; a line that starts with # is a comment.", source)
	case len(tokens) < g.MinTokens:
		return fmt.Sprintf("the list of forbidden tokens is too short (%s). Put back what is missing; lower --min-tokens only when an entry was taken out on purpose.", source)
	}
	return ""
}

// Bases is what a branch is compared with, best first. A required scan takes
// only the main of the server: a commit of the local main can still be private.
func (g Gate) Bases() []string {
	const published = "refs/remotes/origin/main"
	if g.RequireList {
		return []string{published}
	}
	return []string{published, "refs/heads/main"}
}

// Result is what a scan found: paths that must not be staged at all, and
// places that match a token.
type Result struct {
	Refused  []string
	Findings []string
	Commits  []string // the ids of the commits that the scan of a branch looked at
}

// Clean is what to print when a scan found nothing. A branch without a commit
// of its own must not read like a clean change. A tag has a text too, and a
// push can send it, but only the commits of a branch are read.
func (r Result) Clean(mode string) string {
	const ok, tags = "check-forbidden-tokens: OK -- ", "The text of tags is not read.\n"
	switch {
	case mode != "branch":
		return ok + mode + " scan clean.\n"
	case len(r.Commits) == 0:
		return ok + "the branch scan looked at no commit: there is none that the base does not have.\n" + tags
	}
	return ok + "branch scan clean.\n" + tags
}

// Report is what to print about a result, or "" when it is clean.
func (r Result) Report() string {
	entries := slices.Concat(r.Refused, r.Findings)
	if len(entries) == 0 {
		return ""
	}
	out := "check-forbidden-tokens: FAILED -- this repo is PUBLIC; the private project's identifiers must not enter a tracked file, a commit or a PR body:\n  - " +
		strings.Join(entries, "\n  - ") + "\n"
	if len(r.Findings) > 0 {
		out += "The matched text is deliberately not printed (this output can reach a public log); compare the place with your list. Change the commit that has it: a later commit that takes it out still publishes it.\n"
	}
	return out
}

// in is each token that the text holds.
func (t Tokens) in(text string) Tokens {
	lowered := strings.ToLower(text)
	var out Tokens
	for _, token := range t {
		if strings.Contains(lowered, token) {
			out = append(out, token)
		}
	}
	return out
}

// find is the finding about a place whose text holds a token, or none.
func (t Tokens) find(place, text string) []string {
	if len(t.in(text)) == 0 {
		return nil
	}
	return []string{place + " matches a forbidden token"}
}

// Redact masks each part of a path that holds a token. It masks the part as a
// whole: what is left of it could give away the rest of a longer token.
func (t Tokens) Redact(name string) string {
	const mask = "<redacted>"
	parts := strings.Split(name, "/")
	for i, part := range parts {
		if len(t.in(part)) > 0 {
			parts[i] = mask
		}
	}
	for _, token := range t.in(name) {
		if strings.Contains(token, "/") {
			return mask
		}
	}
	return strings.Join(parts, "/")
}

// StagedChange is what git prints about the index, in the forms that the shell
// asks for: names and counts end in NUL, and the diff has any context.
type StagedChange struct {
	Names   string
	Numstat string
	Diff    string
}

// Staged scans the paths and the added lines, and refuses a path whose content
// nobody can review.
func (t Tokens) Staged(c StagedChange, allowBinary bool) (Result, error) {
	var out Result
	refuse := func(path, why string) {
		out.Refused = append(out.Refused, fmt.Sprintf("refusing to stage '%s': %s", t.Redact(path), why))
	}
	for _, name := range records(c.Names) {
		if reason := unreviewable(name); reason != "" {
			refuse(name, fmt.Sprintf("unreviewable artifact (%s); it must never be tracked.", reason))
		}
		out.Findings = append(out.Findings, t.find(fmt.Sprintf("staged path '%s'", t.Redact(name)), name)...)
	}
	for _, name := range binaries(c.Numstat) {
		if !allowBinary && unreviewable(name) == "" {
			refuse(name, "git reports it as binary, so its content cannot be scanned for tokens (set DOTFILES_ALLOW_BINARY=1 to override deliberately).")
		}
	}
	added, _, err := additions(c.Diff)
	if err != nil {
		return Result{}, err
	}
	for _, line := range added {
		out.Findings = append(out.Findings, t.find(fmt.Sprintf("staged added line %s:%d", t.Redact(line.file), line.number), line.text)...)
	}
	return out, nil
}

// records splits what git ends with NUL.
func records(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return r == 0 })
}

// unreviewable is why a path can never be reviewed for tokens, or "".
func unreviewable(name string) string {
	const cache = ".terraform"
	parts := strings.Split(name, "/")
	if slices.Contains(parts, cache) {
		return "lives under " + cache + "/"
	}
	base := strings.ToLower(parts[len(parts)-1])
	for _, pattern := range []string{"*.tfplan", "*.tfplan.*", "*.tfstate", "*.tfstate.*", "terraform.tfvars", "*.auto.tfvars", "backend.hcl", "*.tfbackend"} {
		if matched, _ := path.Match(pattern, base); matched {
			return "matches " + pattern
		}
	}
	return ""
}

// binaries is the paths that `git diff --numstat -z` counts no lines for. A
// rename leaves its path empty and puts the old and the new one behind it.
func binaries(numstat string) []string {
	var out []string
	fields := strings.Split(numstat, "\x00")
	for len(fields) > 0 {
		entry := strings.SplitN(fields[0], "\t", 3)
		fields = fields[1:]
		if len(entry) < 3 {
			continue
		}
		name := entry[2]
		if name == "" {
			if len(fields) < 2 {
				return out
			}
			name, fields = fields[1], fields[2:]
		}
		if entry[0] == "-" && entry[1] == "-" {
			out = append(out, name)
		}
	}
	return out
}

// addition is one line that a diff adds, or, with the number 0, the name of a
// file that it adds, changes or renames.
type addition struct {
	commit  string
	parents int // how many parents the commit is compared with, one after the other
	file    string
	number  int
	text    string
}

// additions reads the diff of the index, or what `git log --raw --patch` prints
// with a line "commit ID PARENT..." before the diff with each parent. The first
// character says what a line of a hunk is: a sign, also before a text that
// looks like a header ("+++ x"). The next header starts with another one. The
// ids are those of every commit in the log.
//
// A line that is none of these is an error, never skipped: what follows it
// would go unread. So is a commit that comes once more than it has parents, a
// hunk with fewer lines than its header says, and a line without its end: there
// the diff was cut. The error does not show the line.
func additions(diff string) ([]addition, map[string]int, error) {
	commit := regexp.MustCompile(`^commit ([0-9a-f]+) ?((?:[0-9a-f]+ ?)*)\n$`)
	// The mode and the id before and after, the status, and for a rename the old name first.
	file := regexp.MustCompile(`^:\d+ \d+ [0-9a-f]+ [0-9a-f]+ ([A-Z])\d*\t(?:[^\t]+\t)?([^\t]+)\n$`)
	hunk := regexp.MustCompile(`^@@ -\d+(?:,(\d+))? \+(\d+)(?:,(\d+))? @@`)
	header := regexp.MustCompile(`^(?:\n|diff --git |index |(?:old|new|new file|deleted file) mode |(?:dis)?similarity index |(?:rename|copy) (?:from|to) |--- )`)
	// Only the diff of the index has these: a binary, which Staged refuses, and a file in conflict.
	contentless := regexp.MustCompile(`^(?:Binary files |\* Unmerged path )`)

	// One for each parent, and one for a commit without any.
	diffs := func(parents string) int { return max(1, len(strings.Fields(parents))) }
	// How many lines a hunk has on one side. git leaves out a 1.
	count := func(digits string) int {
		if digits == "" {
			return 1
		}
		lines, _ := strconv.Atoi(digits)
		return lines
	}

	var out []addition
	ids := map[string]int{}
	at := addition{parents: 1}
	inHunk, read := false, 0
	oldLeft, newLeft := 0, 0 // the lines of the hunk that are still to come
	unreadable := func() error {
		where := ""
		if at.commit != "" {
			where = fmt.Sprintf(" (commit %.12s)", at.commit)
		}
		return fmt.Errorf("cannot read line %d of git's diff%s, so the scan is not complete", read, where)
	}
	for line := range strings.Lines(diff) {
		read++
		if !strings.HasSuffix(line, "\n") {
			return nil, nil, unreadable()
		}
		if inHunk && strings.ContainsRune(`+- \`, rune(line[0])) {
			if line[0] == '+' {
				at.text = line[1:]
				out = append(out, at)
			}
			if line[0] == '+' || line[0] == ' ' {
				at.number++
				newLeft--
			}
			if line[0] == '-' || line[0] == ' ' {
				oldLeft--
			}
			continue
		}
		if oldLeft > 0 || newLeft > 0 {
			return nil, nil, unreadable()
		}
		inHunk = false
		if m := commit.FindStringSubmatch(line); m != nil && ids[m[1]] < diffs(m[2]) {
			at = addition{commit: m[1], parents: diffs(m[2])}
			ids[at.commit]++
		} else if m := file.FindStringSubmatch(line); m != nil {
			if name := unquoted(m[2]); m[1] != "D" {
				out = append(out, addition{commit: at.commit, parents: at.parents, file: name, text: name})
			}
		} else if name, ok := strings.CutPrefix(line, "+++ "); ok {
			at.file = strings.TrimPrefix(unquoted(strings.TrimSpace(name)), "b/")
		} else if m := hunk.FindStringSubmatch(line); m != nil && at.file != "" {
			inHunk = true
			at.number, _ = strconv.Atoi(m[2])
			oldLeft, newLeft = count(m[1]), count(m[3])
		} else if header.MatchString(line) || at.commit == "" && contentless.MatchString(line) {
			if strings.HasPrefix(line, "diff ") {
				at.file = ""
			}
		} else {
			return nil, nil, unreadable()
		}
	}
	if oldLeft > 0 || newLeft > 0 {
		read++ // the line that is not there
		return nil, nil, unreadable()
	}
	return out, ids, nil
}

// unquoted is a name without the quotes that git puts around one with a
// control character, a quote or a backslash.
func unquoted(name string) string {
	if plain, err := strconv.Unquote(name); err == nil {
		return plain
	}
	return name
}

// CommitMessage is what a commit-msg hook can know of a message.
type CommitMessage struct {
	Text   string
	Editor string // $GIT_EDITOR, which git sets to ":" when it opens no editor
	Config string // `git config --list -z`
}

// Message scans a message without what the config says that git takes out of it
// after an editor. The modes "default" and "strip" take out the comment lines,
// which name the branch. The mode "scissors" takes out what is below the
// scissors, and with commit.verbose every mode does: there the diff begins.
// The staged scan covers both. All else is scanned.
//
// A hook does not see the options --cleanup and --verbose. So it also scans
// the diff of --verbose. The scan of the branch reads what git recorded in the
// end.
func (t Tokens) Message(m CommitMessage) Result {
	comment, cleanup, diff := "#", "default", false
	for _, setting := range records(m.Config) {
		switch name, value, _ := strings.Cut(setting, "\n"); name {
		case "core.commentchar", "core.commentstring":
			comment = value
		case "commit.cleanup":
			cleanup = value
		case "commit.verbose":
			level, _ := strconv.Atoi(value)
			diff = level > 0 || slices.Contains([]string{"true", "yes", "on"}, strings.ToLower(value))
		}
	}
	// With "auto", git chooses a character that the message does not use.
	edited := m.Editor != ":" && comment != "" && !strings.EqualFold(comment, "auto")
	uncommented := edited && (cleanup == "default" || cleanup == "strip")
	cut := edited && (cleanup == "scissors" || diff)
	var kept []string
	for line := range strings.Lines(m.Text) {
		if cut && line == comment+" ------------------------ >8 ------------------------\n" {
			break
		}
		if !uncommented || !strings.HasPrefix(line, comment) {
			kept = append(kept, line)
		}
	}
	return Result{Findings: t.lines("commit message line ", strings.Join(kept, ""))}
}

// lines scans a text; the label comes before each line's number.
func (t Tokens) lines(label, text string) []string {
	var out []string
	number := 0
	for line := range strings.Lines(text) {
		number++
		out = append(out, t.find(label+strconv.Itoa(number), line)...)
	}
	return out
}

var errOtherCommits = errors.New("the log of the changes and the log of the messages do not hold the same commits, so the scan is not complete")

// BranchLog is what git prints about the commits of a branch.
type BranchLog struct {
	Changes  string // what additions reads
	Messages string // of each commit: a line each with the id, the author and the committer, then the message and NUL
	Shallow  string // the ids of the commits whose parents this clone lacks
}

// Branch scans what every commit of a branch adds, its message, and the names
// and addresses of its author and its committer. A finding is the commit with
// one of the two, or with a file or the message and how often it matches: this
// report goes into the public log of a CI run.
func (t Tokens) Branch(log BranchLog) (Result, error) {
	var places []string
	matches := map[string]int{}
	note := func(place string) {
		if matches[place] == 0 {
			places = append(places, place)
		}
		matches[place]++
	}
	// A merge is compared with each parent. Only what no parent has is new.
	seen := map[addition]int{}
	added, ids, err := additions(log.Changes)
	if err != nil {
		return Result{}, err
	}
	for id := range strings.FieldsSeq(log.Shallow) {
		if ids[id] > 0 {
			return Result{}, fmt.Errorf("this is a shallow clone without the commits behind %.12s, so the scan is not complete (get them with: git fetch --unshallow)", id)
		}
	}
	for _, added := range added {
		if len(t.in(added.text)) == 0 {
			continue
		}
		if seen[added]++; seen[added] == added.parents {
			note(fmt.Sprintf("commit %.12s, file %q", added.commit, t.Redact(added.file)))
		}
	}
	recorded := records(log.Messages)
	if len(recorded) != len(ids) {
		return Result{}, errOtherCommits
	}
	var out Result
	for i, record := range recorded {
		fields := strings.SplitN(record, "\n", 4)
		if len(fields) < 4 {
			return Result{}, fmt.Errorf("cannot read entry %d of git's log of the messages, so the scan is not complete", i+1)
		}
		id, author, committer, message := fields[0], fields[1], fields[2], fields[3]
		if ids[id] == 0 {
			return Result{}, errOtherCommits
		}
		delete(ids, id) // a second message of this commit would hide the missing one of another
		out.Commits = append(out.Commits, id)
		if len(t.in(author)) > 0 {
			places = append(places, fmt.Sprintf("commit %.12s, author", id))
		}
		if len(t.in(committer)) > 0 {
			places = append(places, fmt.Sprintf("commit %.12s, committer", id))
		}
		for line := range strings.Lines(message) {
			if len(t.in(line)) > 0 {
				note(fmt.Sprintf("commit %.12s, message", id))
			}
		}
	}
	for _, place := range places {
		if count := matches[place]; count > 0 {
			place += ": " + strconv.Itoa(count)
		}
		out.Findings = append(out.Findings, place)
	}
	return out, nil
}

// File scans a whole text, such as the body of a pull request.
func (t Tokens) File(name, text string) Result {
	return Result{Findings: t.lines(t.Redact(name)+":", text)}
}

// Blob is a tracked file.
type Blob struct{ ID, Path string }

// Blobs reads `git ls-tree -r -z`. A submodule's entry is a commit of another
// repository, so it is left out.
func Blobs(listing string) ([]Blob, error) {
	var out []Blob
	for i, record := range records(listing) {
		meta, name, _ := strings.Cut(record, "\t")
		fields := strings.Fields(meta)
		if len(fields) != 3 || name == "" {
			return nil, fmt.Errorf("git ls-tree: entry %d is not a mode, a type, an id and a path", i+1)
		}
		if fields[1] == "blob" {
			out = append(out, Blob{ID: fields[2], Path: name})
		}
	}
	return out, nil
}

// Tree scans every tracked path, and every blob in the answer of `git cat-file
// --batch`. A diff never shows a token that is already committed; this does. It
// skips a binary, which cannot be scanned, and stops at an answer it cannot
// follow: a scan of a part would look like a clean one.
func (t Tokens) Tree(blobs []Blob, batch []byte) (Result, error) {
	var out []string
	for _, blob := range blobs {
		out = append(out, t.find(fmt.Sprintf("tracked path '%s'", t.Redact(blob.Path)), blob.Path)...)
	}
	for _, blob := range blobs {
		header, rest, _ := bytes.Cut(batch, []byte("\n"))
		digits, ok := strings.CutPrefix(string(header), blob.ID+" blob ")
		size, err := strconv.ParseUint(digits, 10, 31)
		if !ok || err != nil || uint64(len(rest)) <= size {
			return Result{}, errors.New("git cat-file did not return blob " + blob.ID)
		}
		content := rest[:size]
		batch = rest[size+1:]
		if !bytes.ContainsRune(content, 0) {
			out = append(out, t.lines(fmt.Sprintf("tracked %s:", t.Redact(blob.Path)), string(content))...)
		}
	}
	return Result{Findings: out}, nil
}
