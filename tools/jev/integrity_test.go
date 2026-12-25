package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestABuildKnowsTheSourceItCameFrom(t *testing.T) {
	if !sourceMatches(".") {
		t.Error("the directory this test was built from does not match")
	}
	if sourceMatches(t.TempDir()) {
		t.Error("an empty directory matches")
	}
}

func TestOneChangedOrNewFileMakesTheBuildOld(t *testing.T) {
	files, err := sourceFiles(os.DirFS("."))
	if err != nil {
		t.Fatal(err)
	}
	checkout := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		path := filepath.Join(checkout, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for name, text := range files {
		write(name, string(text))
	}
	if !sourceMatches(checkout) {
		t.Fatal("a copy of the source does not match")
	}
	write("internal/launch/launch.go", string(files["internal/launch/launch.go"])+"\n")
	if sourceMatches(checkout) {
		t.Fatal("a changed file was not noticed")
	}
	write("internal/launch/launch.go", string(files["internal/launch/launch.go"]))
	write("internal/launch/added.go", "package launch\n")
	if sourceMatches(checkout) {
		t.Fatal("a new file was not noticed")
	}
}

func TestTheFactsSayWhetherTheBuildIsCurrent(t *testing.T) {
	for dir, want := range map[string]string{".": `"build_current":true`, t.TempDir(): `"build_current":false`} {
		m := newMachine()
		if code := m.run([]string{"facts", "--json", "--source", dir}, strings.NewReader("")); code != 0 {
			t.Fatalf("exit = %d\n%s", code, m.err)
		}
		if !strings.Contains(m.out.String(), want) {
			t.Fatalf("facts = %s, want %s", m.out, want)
		}
	}
}
