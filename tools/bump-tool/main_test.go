package main

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// fakeUV records each lock and fails in the project named by fails.
type fakeUV struct {
	calls []string
	fails string
}

func (f *fakeUV) Lock(dir string, args []string) error {
	f.calls = append(f.calls, filepath.ToSlash(dir)+": "+strings.Join(args, " "))
	if f.fails != "" && strings.HasSuffix(filepath.ToSlash(dir), f.fails) {
		return errors.New("exit status 2")
	}
	return nil
}

func checkout(t *testing.T) string {
	t.Helper()
	repo := t.TempDir()
	group := "lint = [\n    \"ruff==0.15.22\",\n    \"ty==0.0.77\",\n]\n"
	for path, text := range map[string]string{
		"pyproject.toml":            group,
		"emulator/pyproject.toml":   group,
		"tools/rttm/pyproject.toml": group,
		"config/mise/config.toml":   "[tools]\r\nruff = \"0.15.22\"\r\nty = \"0.0.77\"\r\n",
	} {
		full := filepath.Join(repo, path)
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return repo
}

func texts(t *testing.T, repo string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(repo, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := os.ReadFile(path)
		rel, _ := filepath.Rel(repo, path)
		out[filepath.ToSlash(rel)] = string(text)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestRunMovesEveryPinAndLocksEveryProject(t *testing.T) {
	repo, uv := checkout(t), &fakeUV{}
	want := texts(t, repo)
	for path, text := range want {
		want[path] = strings.ReplaceAll(text, "0.15.22", "0.15.23")
	}
	var stdout, stderr strings.Builder
	if code := run([]string{"--repo", repo, "ruff", "0.15.23"}, uv, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if got := texts(t, repo); !maps.Equal(got, want) {
		t.Errorf("got %q", got)
	}
	root := filepath.ToSlash(repo)
	lock := ": lock --upgrade-package ruff"
	if want := []string{root + lock, root + "/emulator" + lock, root + "/tools/rttm" + lock}; !slices.Equal(uv.calls, want) {
		t.Errorf("locks %q, want %q", uv.calls, want)
	}
	for _, line := range []string{
		"set root lint group: pyproject.toml -> ruff 0.15.23 (sites: 1)",
		"$ (cd emulator && uv lock --upgrade-package ruff)",
		"uv add --group lint 'ruff==0.15.23'",
	} {
		if !strings.Contains(stdout.String(), line) {
			t.Errorf("stdout lacks %q:\n%s", line, stdout.String())
		}
	}
}

func TestDryRunOnlyPrints(t *testing.T) {
	repo, uv := checkout(t), &fakeUV{}
	before := texts(t, repo)
	var stdout, stderr strings.Builder
	if code := run([]string{"--dry-run", "--repo", repo, "ty", "0.0.79"}, uv, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	if !maps.Equal(texts(t, repo), before) || len(uv.calls) != 0 {
		t.Errorf("a dry run wrote a file or called uv: %q", uv.calls)
	}
	for _, line := range []string{"would set mise config: config/mise/config.toml -> ty 0.0.79", "$ (cd tools/rttm && uv lock"} {
		if !strings.Contains(stdout.String(), line) {
			t.Errorf("stdout lacks %q:\n%s", line, stdout.String())
		}
	}
}

func TestNoLockSkipsUV(t *testing.T) {
	repo, uv := checkout(t), &fakeUV{}
	var stdout, stderr strings.Builder
	if code := run([]string{"--no-lock", "--repo", repo, "ty", "0.0.79"}, uv, &stdout, &stderr); code != 0 || len(uv.calls) != 0 {
		t.Errorf("exit %d, calls %q", code, uv.calls)
	}
	if got := texts(t, repo)["pyproject.toml"]; !strings.Contains(got, "ty==0.0.79") {
		t.Errorf("got %q", got)
	}
}

func TestAProblemInOneFileWritesNone(t *testing.T) {
	for name, damage := range map[string]func(path string) error{
		"no exact pin":   func(path string) error { return os.WriteFile(path, []byte(`lint = ["ruff>=0.15"]`), 0o600) },
		"a missing file": os.Remove,
	} {
		repo, uv := checkout(t), &fakeUV{}
		if err := damage(filepath.Join(repo, "tools", "rttm", "pyproject.toml")); err != nil {
			t.Fatal(err)
		}
		before := texts(t, repo)
		var stdout, stderr strings.Builder
		if code := run([]string{"--repo", repo, "ruff", "0.15.23"}, uv, &stdout, &stderr); code != 1 {
			t.Errorf("%s: exit %d", name, code)
		}
		if !maps.Equal(texts(t, repo), before) || len(uv.calls) != 0 {
			t.Errorf("%s: wrote a file or called uv: %q", name, uv.calls)
		}
		if got := stderr.String(); !strings.Contains(got, "bump-tool: tools/rttm/pyproject.toml: ") || !strings.Contains(got, "bump-tool: nothing written") {
			t.Errorf("%s: stderr %q", name, got)
		}
	}
}

func TestAFailedLockStopsTheRest(t *testing.T) {
	repo, uv := checkout(t), &fakeUV{fails: "/emulator"}
	var stdout, stderr strings.Builder
	if code := run([]string{"--repo", repo, "ruff", "0.15.23"}, uv, &stdout, &stderr); code != 1 || len(uv.calls) != 2 {
		t.Errorf("exit %d, calls %q", code, uv.calls)
	}
	if got := stderr.String(); !strings.Contains(got, "the step above failed: exit status 2") {
		t.Errorf("stderr %q", got)
	}
	if strings.Contains(stdout.String(), "next:") {
		t.Errorf("stdout names the next step after a failure:\n%s", stdout.String())
	}
}

func TestBadArgumentsAreAUsageError(t *testing.T) {
	for _, args := range [][]string{{"mypy", "1.0"}, {"ruff", "latest"}, {"ruff"}, {}, {"ruff", "1.0", "extra"}, {"--nope", "ruff", "1.0"}} {
		var stdout, stderr strings.Builder
		if code := run(args, &fakeUV{}, &stdout, &stderr); code != 2 || stderr.Len() == 0 {
			t.Errorf("%q: exit %d, stderr %q", args, code, stderr.String())
		}
	}
	var stdout, stderr strings.Builder
	if code := run([]string{"-h"}, &fakeUV{}, &stdout, &stderr); code != 0 {
		t.Errorf("help exits %d", code)
	}
}
