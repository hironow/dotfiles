package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/goccy/go-json/jsontext"
	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/homeplan"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/hookown"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

// realHome is a home below a temporary directory, as sync_agents.py names it.
func realHome(t *testing.T, base, key string) (request homeRequest, file string) {
	t.Helper()
	directory := filepath.Join(base, "."+key)
	file = filepath.Join(directory, homeplan.FileName(hookown.Harness(key)))
	scripts := `{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"bash \"` +
		filepath.ToSlash(directory) + `/hooks/block-commands.sh\"","timeout":30}]}]}`
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(`{"model":"opus","hooks":`+scripts+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	return homeRequest{Key: key, Directory: directory, Harness: hookown.Harness(key), Scripts: jsontext.Value(scripts), ThirdParty: []string{}}, file
}

// realSession runs the command itself, on this machine's disk.
func realSession(t *testing.T, asked request, keys ...string) (answer, []applied) {
	t.Helper()
	var in, out, problem bytes.Buffer
	for _, line := range append([]any{asked}, toApply(keys)...) {
		if err := json.MarshalWrite(&in, line); err != nil {
			t.Fatal(err)
		}
		in.WriteByte('\n')
	}
	if code := run([]string{"hooks", "session"}, &in, &out, &problem); code != 0 {
		t.Fatalf("%s: exit %d: %s", asked.Operation, code, problem.String())
	}
	lines := bytes.Split(bytes.TrimSpace(out.Bytes()), []byte("\n"))
	var first answer
	if err := json.Unmarshal(lines[0], &first); err != nil {
		t.Fatal(err)
	}
	later := make([]applied, len(lines)-1)
	for i, line := range lines[1:] {
		if err := json.Unmarshal(line, &later[i]); err != nil {
			t.Fatal(err)
		}
	}
	t.Logf("%s: %s", asked.Operation, out.String())
	return first, later
}

func toApply(keys []string) (lines []any) {
	for _, key := range keys {
		lines = append(lines, applyRequest{key})
	}
	return lines
}

// A real release, real links and files, and the command as sync starts it.
func TestTheHomesOfARealDisk(t *testing.T) {
	if testing.Short() && runtime.GOOS == "windows" {
		t.Skip("builds a release, and builds it again to check it: the CI job windows-hookrelease runs it")
	}
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", filepath.Join(base, "data"))
	t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
	t.Chdir(filepath.Join("..", ".."))
	claude, claudeFile := realHome(t, base, "claude")
	codex, codexFile := realHome(t, base, "codex")
	homes := []homeRequest{claude, codex}
	registrations := []string{claudeFile, codexFile}
	ask := func(operation string) request {
		return request{Operation: operation, Homes: homes, Registrations: registrations}
	}
	read := func(path string) string { return textOf(t, path) }
	before := read(claudeFile)

	first, _ := realSession(t, ask("preview"))
	if !strings.HasPrefix(first.Release, "unknown: release ") || first.Changed || !slices.Equal(entries(t, base), []string{".claude", ".codex"}) {
		t.Errorf("a preview: %+v, %v", first, entries(t, base))
	}

	first, later := realSession(t, ask("sync"), "claude", "codex")
	if first.Stopped != "" || first.Release != "" || len(later) != 2 {
		t.Fatalf("a sync: %+v, %+v", first, later)
	}
	if later[0].Action != homeplan.Register || later[0].Status != switchjournal.Committed || !strings.Contains(read(claudeFile), "agent-hook") {
		t.Fatalf("claude: %+v\n%s", later[0], read(claudeFile))
	}
	// Only Windows wires Codex from here.
	wantCodex := homeplan.Scripts
	if runtime.GOOS == "windows" {
		wantCodex = homeplan.Register
	}
	if later[1].Action != wantCodex || later[1].Status != switchjournal.Committed {
		t.Fatalf("codex: %+v\n%s", later[1], read(codexFile))
	}

	first, _ = realSession(t, ask("preview"))
	if first.Changed || first.Release != "" || first.Homes[0].Action != homeplan.Nothing {
		t.Errorf("a preview after the sync: %+v", first)
	}

	// The release is wired, so gc keeps it.
	collect := ask("gc")
	collect.Delete = true
	if first, _ = realSession(t, collect); first.Stopped != "" || len(first.Messages) != 1 {
		t.Errorf("gc: %+v", first)
	}

	first, later = realSession(t, ask("uninstall"), "claude", "codex")
	if first.Stopped != "" || strings.Contains(read(claudeFile)+read(codexFile), "agent-hook") {
		t.Errorf("an uninstall: %+v, %+v\n%s\n%s", first, later, read(claudeFile), read(codexFile))
	}
	// Codex's file keeps the emptied groups, so that no other group moves.
	if !sameJSON(t, read(claudeFile), before) {
		t.Errorf("%s is\n%s\nand was\n%s", claudeFile, read(claudeFile), before)
	}

	// A sync that was cut after it wrote the registration.
	at := switchjournal.Place{OS: runtime.GOOS, State: filepath.Join(base, "state", "dotfiles", "agent-hooks")}
	cut := switchjournal.Journal{
		Home: "claude", Kind: switchjournal.Unregister, Stage: switchjournal.File,
		File: switchjournal.FileChange{Path: claudeFile, Old: []byte(`{"hooks":{}}`), New: []byte(read(claudeFile))},
		Mark: switchjournal.MarkChange{Path: at.Mark("claude"), Old: true, New: true},
	}
	if err := os.WriteFile(at.Journal("claude"), cut.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	first, later = realSession(t, ask("install"), "claude")
	if len(first.Messages) != 1 || first.Messages[0] != "agent-hook: claude recovered: restored (recovering interrupted change)" ||
		len(later) != 1 || later[0].Action != homeplan.Installed || later[0].Status != switchjournal.Committed {
		t.Errorf("an install after a cut: %+v, %+v", first, later)
	}
	if left := entries(t, at.State); slices.Contains(left, "switch-claude.json") {
		t.Errorf("the journal is still there: %v", left)
	}
}

func textOf(t *testing.T, path string) string {
	t.Helper()
	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

func entries(t *testing.T, directory string) (names []string) {
	t.Helper()
	all, err := os.ReadDir(directory)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range all {
		names = append(names, entry.Name())
	}
	return names
}

func sameJSON(t *testing.T, one, two string) bool {
	t.Helper()
	a, b := jsontext.Value(one), jsontext.Value(two)
	if err := a.Canonicalize(); err != nil {
		t.Fatal(err)
	}
	if err := b.Canonicalize(); err != nil {
		t.Fatal(err)
	}
	return string(a) == string(b)
}
