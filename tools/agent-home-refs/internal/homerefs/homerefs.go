// Package homerefs finds the file references in deployed agent instructions,
// and decides which of them are dead. The sync rewrites docs/agents/ to a path
// in the agent home, with the separators of the machine it runs on.
package homerefs

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Reference is a path that an instruction file names.
type Reference struct {
	// Written is the reference as the file has it.
	Written string
	// Path is what must exist: for a pattern, the folder before its first star.
	Path      string
	Directory bool
}

// MetBy says whether what stands at the path is what the reference needs.
func (r Reference) MetBy(found, directory bool) bool {
	return found && (directory || !r.Directory)
}

// File is one instruction file, with the references that nothing met.
type File struct {
	Name string
	Text string
	Dead []string
}

const guides = "docs/agents/"

type span struct{ start, end int }

// paths is where the text names an absolute path: /Users/, /home/, ~/, or a
// Windows drive with either separator. A drive letter follows no word
// character, or the s:/ of https:// would be one.
func paths(text string) []span {
	pattern := regexp.MustCompile(`(?:/Users/|/home/|~/)[\p{L}\p{N}_@./*-]+|[A-Za-z]:[\\/][\p{L}\p{N}_@.\\/*-]+`)
	var out []span
	for from := 0; ; {
		at := pattern.FindStringIndex(text[from:])
		if at == nil {
			return out
		}
		found := span{from + at[0], from + at[1]}
		before, _ := utf8.DecodeLastRuneInString(text[:found.start])
		if unicode.IsLetter(rune(text[found.start])) && wordRune(before) {
			from = found.start + 1
			continue
		}
		out = append(out, found)
		from = found.end
	}
}

func wordRune(r rune) bool {
	return r == '_' || unicode.In(r, unicode.L, unicode.N)
}

// Required is the references of a text that must resolve: patterns, and files
// of the types that the sync distributes.
func Required(text, userHome string) []Reference {
	var out []Reference
	for _, at := range paths(text) {
		written := strings.TrimRight(text[at.start:at.end], ".,;:'\")")
		full := written
		if rest, ok := strings.CutPrefix(written, "~/"); ok {
			full = userHome + "/" + rest
		}
		if fixed, _, ok := strings.Cut(full, "*"); ok {
			folder := fixed[:strings.LastIndexAny(fixed, `/\`)+1]
			out = append(out, Reference{Written: written, Path: folder, Directory: true})
			continue
		}
		if slices.Contains([]string{".md", ".sh", ".yaml"}, path.Ext(full)) {
			out = append(out, Reference{Written: written, Path: full})
		}
	}
	return out
}

// Problems is what is wrong in the instruction files of one agent home.
func Problems(home string, files []File) []string {
	if len(files) == 0 {
		return []string{home + ": no instruction files found (wrong home?)"}
	}
	var out []string
	for _, f := range files {
		for _, dead := range f.Dead {
			out = append(out, fmt.Sprintf("%s: dead path reference '%s'", f.Name, dead))
		}
		for _, line := range bareGuides(f.Text) {
			out = append(out, fmt.Sprintf("%s:%d: bare '%s' reference (sync path-rewrite miss?)", f.Name, line, guides))
		}
		if strings.Contains(f.Text, "README-agents-setup") {
			out = append(out, f.Name+": references README-agents-setup.md (not distributed)")
		}
	}
	return out
}

// bareGuides is the lines that name a guide outside an absolute path.
func bareGuides(text string) []int {
	rewritten := paths(text)
	var out []int
	for from := 0; ; {
		next := strings.Index(text[from:], guides)
		if next < 0 {
			return out
		}
		at := from + next
		if !slices.ContainsFunc(rewritten, func(s span) bool { return s.start <= at && at < s.end }) {
			out = append(out, 1+strings.Count(text[:at], "\n"))
		}
		from = at + len(guides)
	}
}

// Report is what the command prints for the homes it checked.
func Report(homes, problems []string) string {
	if len(problems) == 0 {
		return fmt.Sprintf("OK: all instruction-file references resolve in %s\n", strings.Join(homes, ", "))
	}
	return "DEAD REFERENCES FOUND:\n  - " + strings.Join(problems, "\n  - ") + "\n"
}
