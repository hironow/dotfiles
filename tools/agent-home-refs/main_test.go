package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// agentHome writes an agent home under a user home that ~ then means.
func agentHome(t *testing.T, files map[string]string) string {
	t.Helper()
	user := t.TempDir()
	t.Setenv("HOME", user)
	t.Setenv("USERPROFILE", user)
	home := filepath.Join(user, ".claude")
	if err := os.MkdirAll(filepath.Join(home, "docs", "agents"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range files {
		if err := os.WriteFile(filepath.Join(home, filepath.FromSlash(name)), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func check(args ...string) (code int, stdout, stderr string) {
	var out, errs strings.Builder
	code = run(args, &out, &errs)
	return code, out.String(), errs.String()
}

func TestRunAcceptsAHomeWhoseReferencesResolve(t *testing.T) {
	home := agentHome(t, map[string]string{
		"AGENTS.md":              "~/.claude/docs/agents/testing.md ~/.claude/docs/agents/*.md ~/.claude/hooks/",
		"docs/agents/testing.md": "~/.claude/AGENTS.md",
	})
	for _, args := range [][]string{nil, {home}} {
		if code, stdout, stderr := check(args...); code != 0 || !strings.HasPrefix(stdout, "OK: ") || !strings.Contains(stdout, home) || stderr != "" {
			t.Errorf("%q: code = %d, stdout = %q, stderr = %q", args, code, stdout, stderr)
		}
	}
}

func TestRunResolvesANativePath(t *testing.T) {
	home := agentHome(t, map[string]string{"docs/agents/testing.md": ""})
	// The sync writes the home as the machine spells it, then slashes.
	text := "see " + home + "/docs/agents/testing.md and " + home + "/docs/agents/gone.md"
	if err := os.WriteFile(filepath.Join(home, "CLAUDE.md"), []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	_, stdout, _ := check(home)
	if strings.Contains(stdout, "testing.md") {
		t.Errorf("a path that exists is reported: %q", stdout)
	}
}

func TestRunListsTheDeadReferences(t *testing.T) {
	home := agentHome(t, map[string]string{
		"CLAUDE.md":           "~/.claude/AGENTS.md ~/.claude/CLAUDE.md",
		"docs/agents/a.md":    "~/nowhere/*.md ~/.claude/CLAUDE.md/*.md",
		"docs/agents/b.md":    "see docs/agents/a.md",
		"docs/agents/not.txt": "~/gone.md",
	})
	empty := t.TempDir()
	want := `DEAD REFERENCES FOUND:
  - CLAUDE.md: dead path reference '~/.claude/AGENTS.md'
  - a.md: dead path reference '~/nowhere/*.md'
  - a.md: dead path reference '~/.claude/CLAUDE.md/*.md'
  - b.md:1: bare 'docs/agents/' reference (sync path-rewrite miss?)
  - ` + empty + `: no instruction files found (wrong home?)
`
	if code, stdout, stderr := check(home, empty); code != 1 || stdout != want || stderr != "" {
		t.Errorf("code = %d, stderr = %q, stdout:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}
}

func TestRunStopsOnWhatItCannotRead(t *testing.T) {
	home := agentHome(t, nil)
	if err := os.Mkdir(filepath.Join(home, "AGENTS.md"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{home}, {"--unknown"}} {
		if code, stdout, stderr := check(args...); code != 2 || stdout != "" || stderr == "" {
			t.Errorf("%q: code = %d, stdout = %q, stderr = %q", args, code, stdout, stderr)
		}
	}
	if code, _, stderr := check("--help"); code != 0 || !strings.Contains(stderr, "AGENT_HOME") {
		t.Errorf("--help: code = %d, stderr = %q", code, stderr)
	}
}
