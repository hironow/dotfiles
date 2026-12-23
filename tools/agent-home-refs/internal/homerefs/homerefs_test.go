package homerefs

import (
	"slices"
	"testing"
)

const user = "/home/me"

func TestRequiredFindsWhatMustExist(t *testing.T) {
	file := func(written string) []Reference { return []Reference{{Written: written, Path: written}} }
	folder := func(written, path string) []Reference {
		return []Reference{{Written: written, Path: path, Directory: true}}
	}
	for _, c := range []struct {
		name, text string
		want       []Reference
	}{
		{"macOS", "see /Users/x/.claude/docs/agents/a.md", file("/Users/x/.claude/docs/agents/a.md")},
		{"Linux", "see /home/x/run.sh", file("/home/x/run.sh")},
		{"tilde", "see ~/dotfiles/a.yaml", []Reference{{Written: "~/dotfiles/a.yaml", Path: "/home/me/dotfiles/a.yaml"}}},
		{"Windows, mixed separators", `see C:\Users\x\.claude/docs/agents/a.md`, file(`C:\Users\x\.claude/docs/agents/a.md`)},
		{"Windows, slashes", "C:/x/a.md", file("C:/x/a.md")},
		{"Windows, in a Markdown link", `[x](D:\x\.claude/a.md)`, file(`D:\x\.claude/a.md`)},
		{"after a letter of another script", "は~/a.md", []Reference{{Written: "~/a.md", Path: "/home/me/a.md"}}},
		{"a name in another script", "~/メモ1.md", []Reference{{Written: "~/メモ1.md", Path: "/home/me/メモ1.md"}}},
		{"punctuation after the path", "`~/a.md`, (~/b.md). ~/c.md.", []Reference{
			{Written: "~/a.md", Path: "/home/me/a.md"}, {Written: "~/b.md", Path: "/home/me/b.md"}, {Written: "~/c.md", Path: "/home/me/c.md"},
		}},
		{"another file type", "~/a.txt ~/a ~/.claude/ ~/a.md/ ~/a.mdx", nil},
		{"a pattern in a folder", "~/x/docs/*.md", folder("~/x/docs/*.md", "/home/me/x/docs/")},
		{"a pattern after a prefix", "~/x/ROOT_*.md", folder("~/x/ROOT_*.md", "/home/me/x/")},
		{"a pattern of any type", "~/x/*", folder("~/x/*", "/home/me/x/")},
		{"a pattern in a Windows folder", `C:\x\docs\*.md`, folder(`C:\x\docs\*.md`, `C:\x\docs\`)},
		{"two stars", "/home/x/*/b/*.md", folder("/home/x/*/b/*.md", "/home/x/")},
		{"a URL", "[a](https://example.com/docs/a.md) http://example.com/b.yaml", nil},
		{"a path in a URL", "https://example.com/home/x/a.md", file("/home/x/a.md")},
		{"a drive after a letter of another script", "はC:/x/a.md", nil},
		{"a drive after a digit or an underscore", "1C:/x/a.md _C:/x/a.md", nil},
		{"a bare name", "docs/agents/a.md a.md ./a.md", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Required(c.text, user); !slices.Equal(got, c.want) {
				t.Errorf("Required(%q) = %+v, want %+v", c.text, got, c.want)
			}
		})
	}
}

func TestReferenceIsMetByWhatStandsAtItsPath(t *testing.T) {
	for _, c := range []struct {
		needsDirectory, found, directory, want bool
	}{
		{false, false, false, false},
		{false, true, false, true},
		{false, true, true, true},
		{true, false, false, false},
		{true, true, false, false},
		{true, true, true, true},
	} {
		if got := (Reference{Directory: c.needsDirectory}).MetBy(c.found, c.directory); got != c.want {
			t.Errorf("%+v: met = %v", c, got)
		}
	}
}

func TestProblems(t *testing.T) {
	for _, c := range []struct {
		name  string
		files []File
		want  []string
	}{
		{"no files", nil, []string{"/h: no instruction files found (wrong home?)"}},
		{"clean", []File{{Name: "AGENTS.md", Text: "see /h/docs/agents/a.md"}}, []string{
			"AGENTS.md:1: bare 'docs/agents/' reference (sync path-rewrite miss?)",
		}},
		{"rewritten", []File{{Name: "AGENTS.md", Text: "~/.claude/docs/agents/a.md C:\\x/docs/agents/b.md /home/x/docs/agents/ /Users/x/docs/agents/*.md"}}, nil},
		{"bare, with its line", []File{{Name: "AGENTS.md", Text: "~/docs/agents/a.md\n\ndocs/agents/b.md docs/agents/\n"}}, []string{
			"AGENTS.md:3: bare 'docs/agents/' reference (sync path-rewrite miss?)",
			"AGENTS.md:3: bare 'docs/agents/' reference (sync path-rewrite miss?)",
		}},
		{"directly after a rewritten one", []File{{Name: "a.md", Text: "~/x,docs/agents/b.md"}}, []string{
			"a.md:1: bare 'docs/agents/' reference (sync path-rewrite miss?)",
		}},
		{"everything, file by file", []File{
			{Name: "AGENTS.md", Text: "docs/agents/ README-agents-setup.md README-agents-setup", Dead: []string{"~/a.md", "~/b.md"}},
			{Name: "CLAUDE.md", Dead: []string{"~/c.md"}},
		}, []string{
			"AGENTS.md: dead path reference '~/a.md'",
			"AGENTS.md: dead path reference '~/b.md'",
			"AGENTS.md:1: bare 'docs/agents/' reference (sync path-rewrite miss?)",
			"AGENTS.md: references README-agents-setup.md (not distributed)",
			"CLAUDE.md: dead path reference '~/c.md'",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := Problems("/h", c.files); !slices.Equal(got, c.want) {
				t.Errorf("Problems = %q, want %q", got, c.want)
			}
		})
	}
}

func TestReport(t *testing.T) {
	if got, want := Report([]string{"/a", "/b"}, nil), "OK: all instruction-file references resolve in /a, /b\n"; got != want {
		t.Errorf("clean report = %q", got)
	}
	if got, want := Report([]string{"/a"}, []string{"x", "y"}), "DEAD REFERENCES FOUND:\n  - x\n  - y\n"; got != want {
		t.Errorf("report = %q", got)
	}
}
