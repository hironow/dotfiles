// Package tokenscan finds locally declared tokens in what is about to become
// public: a private project's id, number, billing account or domain. It names
// the place and the token's position in the list, never the matched text,
// because its report can end up in a public log.
package tokenscan

import (
	"bytes"
	"errors"
	"fmt"
	"iter"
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

// ParseTokens reads one token per line; # starts a comment line.
func ParseTokens(text string) Tokens {
	var out Tokens
	for line := range strings.Lines(text) {
		token := strings.ToLower(strings.TrimSpace(line))
		if token != "" && !strings.HasPrefix(token, "#") && !slices.Contains(out, token) {
			out = append(out, token)
		}
	}
	return out
}

// ListPaths is where the list may be, best first. The list stays outside the
// repository: to track it would publish what it protects.
func ListPaths(explicit, xdgConfig, home string) []string {
	if explicit != "" {
		return []string{explicit}
	}
	out := []string{home + "/.config/dotfiles/forbidden-tokens"}
	if xdgConfig != "" {
		out = append([]string{xdgConfig + "/dotfiles/forbidden-tokens"}, out...)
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

// Refusal is why the gate stops the scan, or "".
func (g Gate) Refusal(list string, tokens Tokens) string {
	switch {
	case g.RequireList && len(tokens) == 0:
		return fmt.Sprintf("--require-list was given and no forbidden token loaded (list: %s). Point $DOTFILES_FORBIDDEN_TOKENS at the list, or drop --require-list to allow the skip.", list)
	case len(tokens) < g.MinTokens:
		return fmt.Sprintf("--min-tokens %d was given and the list holds %d. An entry was dropped, or the floor is stale; neither may pass silently.", g.MinTokens, len(tokens))
	}
	return ""
}

// Result is what a scan found: paths that must not be staged at all, and
// places that match a token.
type Result struct {
	Refused  []string
	Findings []string
}

// Report is what to print about a result, or "" when it is clean.
func (r Result) Report() string {
	entries := slices.Concat(r.Refused, r.Findings)
	if len(entries) == 0 {
		return ""
	}
	out := "check-forbidden-tokens: FAILED -- this repo is PUBLIC; the private project's identifiers must not enter a tracked file, a commit message or a PR body:\n  - " +
		strings.Join(entries, "\n  - ") + "\n"
	if len(r.Findings) > 0 {
		out += "The matched text is deliberately not printed (this output can reach a public log); compare the place with your list. Change the commit that has it: a later commit that takes it out still publishes it.\n"
	}
	return out
}

// matches is the position in the list of each token that the text holds.
func (t Tokens) matches(text string) []int {
	lowered := strings.ToLower(text)
	var out []int
	for i, token := range t {
		if strings.Contains(lowered, token) {
			out = append(out, i+1)
		}
	}
	return out
}

// find is one finding per token that the text holds.
func (t Tokens) find(place, text string) []string {
	var out []string
	for _, position := range t.matches(text) {
		out = append(out, fmt.Sprintf("%s matches forbidden token #%d", place, position))
	}
	return out
}

// redact masks each part of a path that holds a token. It masks the part as a
// whole: what is left of it could give away the rest of a longer token.
func (t Tokens) redact(name string) string {
	const mask = "<redacted>"
	parts := strings.Split(name, "/")
	for i, part := range parts {
		if len(t.matches(part)) > 0 {
			parts[i] = mask
		}
	}
	for _, position := range t.matches(name) {
		if strings.Contains(t[position-1], "/") {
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
func (t Tokens) Staged(c StagedChange, allowBinary bool) Result {
	var out Result
	refuse := func(path, why string) {
		out.Refused = append(out.Refused, fmt.Sprintf("refusing to stage '%s': %s", t.redact(path), why))
	}
	for _, name := range records(c.Names) {
		if reason := unreviewable(name); reason != "" {
			refuse(name, fmt.Sprintf("unreviewable artifact (%s); it must never be tracked.", reason))
		}
		out.Findings = append(out.Findings, t.find(fmt.Sprintf("staged path '%s'", t.redact(name)), name)...)
	}
	for _, name := range binaries(c.Numstat) {
		if !allowBinary && unreviewable(name) == "" {
			refuse(name, "git reports it as binary, so its content cannot be scanned for tokens (set DOTFILES_ALLOW_BINARY=1 to override deliberately).")
		}
	}
	out.Findings = append(out.Findings, t.addedLines("staged", c.Diff)...)
	return out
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

// addedLines scans the added lines of a diff.
func (t Tokens) addedLines(source, diff string) []string {
	var out []string
	for line := range additions(diff) {
		if len(t.matches(line.text)) == 0 {
			continue
		}
		out = append(out, t.find(fmt.Sprintf("%s added line %s:%d", source, t.redact(line.file), line.number), line.text)...)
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
// looks like a header ("+++ x"). The next header starts with another one, so
// the number of lines in the header of a hunk is not needed.
func additions(diff string) iter.Seq[addition] {
	hunk := regexp.MustCompile(`^@@ -[\d,]+ \+(\d+)(?:,\d+)? @@`)
	return func(yield func(addition) bool) {
		at := addition{parents: 1}
		inHunk := false
		for line := range strings.Lines(diff) {
			if inHunk && strings.ContainsRune("+- \\\n", rune(line[0])) {
				if line[0] == '+' {
					at.text = line[1:]
					if !yield(at) {
						return
					}
				}
				if line[0] == '+' || line[0] == ' ' {
					at.number++
				}
				continue
			}
			inHunk = false
			if ids, ok := strings.CutPrefix(line, "commit "); ok {
				id, parents, _ := strings.Cut(strings.TrimSpace(ids), " ")
				at.commit, at.parents = id, max(1, len(strings.Fields(parents)))
			} else if name, ok := changedFile(line); ok {
				if !yield(addition{commit: at.commit, parents: at.parents, file: name, text: name}) {
					return
				}
			} else if name, ok := strings.CutPrefix(line, "+++ "); ok {
				at.file = strings.TrimPrefix(unquoted(strings.TrimSpace(name)), "b/")
			} else if m := hunk.FindStringSubmatch(line); m != nil {
				inHunk = true
				at.number, _ = strconv.Atoi(m[1])
			}
		}
	}
}

// changedFile is the file that a line of `git log --raw` names, unless the
// commit deletes it. A rename has the old name before the new one.
func changedFile(line string) (string, bool) {
	fields := strings.Split(strings.TrimSpace(line), "\t")
	status := fields[0][strings.LastIndex(fields[0], " ")+1:]
	if !strings.HasPrefix(line, ":") || strings.HasPrefix(status, "D") {
		return "", false
	}
	return unquoted(fields[len(fields)-1]), true
}

// unquoted is a name without the quotes that git puts around one with a
// control character, a quote or a backslash.
func unquoted(name string) string {
	if plain, err := strconv.Unquote(name); err == nil {
		return plain
	}
	return name
}

// Message scans the file of a commit-msg hook as git will record it: without
// the comment lines and what is below the scissors. Those name the branch and
// repeat the diff, which the staged scan covers.
func (t Tokens) Message(raw string) Result {
	scissors := regexp.MustCompile(`^#\s*-+\s*>8\s*-+`)
	var kept []string
	for line := range strings.Lines(raw) {
		if scissors.MatchString(line) {
			break
		}
		if !strings.HasPrefix(line, "#") {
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

// Branch scans what every commit of a branch adds, and every message in it. A
// finding is a commit, a file or the message, and how often it matches: this
// report goes into the public log of a CI run. changes is what additions reads.
// Each record of messages is a commit id, a line end and the message, and ends
// in NUL.
func (t Tokens) Branch(changes, messages string) Result {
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
	for added := range additions(changes) {
		if len(t.matches(added.text)) == 0 {
			continue
		}
		if seen[added]++; seen[added] == added.parents {
			note(fmt.Sprintf("commit %.12s, file %q", added.commit, t.redact(added.file)))
		}
	}
	for _, record := range records(messages) {
		id, message, _ := strings.Cut(record, "\n")
		for line := range strings.Lines(message) {
			if len(t.matches(line)) > 0 {
				note(fmt.Sprintf("commit %.12s, message", id))
			}
		}
	}
	var out Result
	for _, place := range places {
		out.Findings = append(out.Findings, fmt.Sprintf("%s: %d", place, matches[place]))
	}
	return out
}

// File scans a whole text, such as the body of a pull request.
func (t Tokens) File(name, text string) Result {
	return Result{Findings: t.lines(t.redact(name)+":", text)}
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
		out = append(out, t.find(fmt.Sprintf("tracked path '%s'", t.redact(blob.Path)), blob.Path)...)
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
			out = append(out, t.lines(fmt.Sprintf("tracked %s:", t.redact(blob.Path)), string(content))...)
		}
	}
	return Result{Findings: out}, nil
}
