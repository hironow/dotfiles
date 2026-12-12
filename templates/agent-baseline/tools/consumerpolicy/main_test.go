package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func repo(t *testing.T) (string, func(...string) string, func(string, string)) {
	t.Helper()
	d := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = d
		b, e := cmd.CombinedOutput()
		if e != nil {
			t.Fatalf("%s: %v", b, e)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-q")
	git("config", "user.name", "Test")
	git("config", "user.email", "test@example.invalid")
	git("config", "core.hooksPath", filepath.Join(d, "no-hooks"))
	put := func(p, s string) {
		t.Helper()
		f := filepath.Join(d, p)
		if e := os.MkdirAll(filepath.Dir(f), 0o755); e != nil {
			t.Fatal(e)
		}
		if e := os.WriteFile(f, []byte(s), 0o600); e != nil {
			t.Fatal(e)
		}
	}
	return d, git, put
}

func TestLayoutIndex(t *testing.T) {
	d, git, put := repo(t)
	put("justfile", "mod glossary\n")
	put("glossary/mod.just", "# example")
	put("Dockerfile", "FROM scratch")
	git("add", ".")
	git("commit", "-qm", "seed")
	git("update-index", "--add", "--cacheinfo", "160000,"+git("rev-parse", "HEAD")+",external")
	put("external/justfile", "external")
	put("untracked/Dockerfile", "ignored")
	if err := layout(d); err != nil {
		t.Fatal(err)
	}
	put("nested/.Justfile", "bad")
	git("add", "nested")
	if err := layout(d); err == nil {
		t.Fatal("nested justfile accepted")
	}
	git("rm", "--cached", "-r", "nested")
	put("docker/api.Dockerfile", "FROM scratch")
	git("add", "docker")
	if err := layout(d); err == nil {
		t.Fatal("mixed layout accepted")
	}
	git("rm", "--cached", "Dockerfile")
	if err := layout(d); err == nil {
		t.Fatal("single docker/*.Dockerfile accepted")
	}
	put("docker/worker.Dockerfile", "FROM scratch")
	git("add", "docker")
	if err := layout(d); err != nil {
		t.Fatal(err)
	}
	git("rm", "--cached", "justfile")
	if err := layout(d); err == nil {
		t.Fatal("missing entry accepted")
	}
}

const lite = `version=1
[[package]]
name="LiteLLM"
version="1.106.2"
source={registry="https://example.invalid/simple"}
[[package]]
name="adapter"
version="1"
source={virtual="."}
dependencies=[{name="litellm"}]
`

func TestLockHistory(t *testing.T) {
	d, git, put := repo(t)
	put("justfile", "# root")
	git("add", ".")
	git("commit", "-qm", "empty")
	base := git("rev-parse", "HEAD")
	commit := func(lock string) string {
		put("uv.lock", lock)
		git("add", "uv.lock")
		git("commit", "--allow-empty", "-qm", "fixture")
		return git("rev-parse", "HEAD")
	}
	first := commit(lite)
	if err := locks(d, base, first); err == nil {
		t.Fatal("new package accepted")
	}
	if err := locks(d, first, first); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, lock string
		bad        bool
	}{{"unrelated", lite + "\n[[package]]\nname='other'\nversion='1'\n", false}, {"upgrade", strings.Replace(lite, "1.106.2", "1.106.3", 1), true}, {"unverified version", strings.Replace(lite, "1.106.2", "unknown", 1), true}, {"optional group", lite + "\n[package.optional-dependencies]\nextra=[{name='litellm'}]\n", true}, {"transitive dev", lite + "\n[[package]]\nname='app'\nversion='1'\n[package.dev-dependencies]\ntest=[{name='adapter'}]\n", true}, {"removed", "version=1\n[[package]]\nname='adapter'\nversion='1'\n", false}} {
		t.Run(tc.name, func(t *testing.T) {
			head := commit(tc.lock)
			if got := locks(d, first, head); (got != nil) != tc.bad {
				t.Fatalf("got %v", got)
			}
		})
	}
	if err := locks(d, "--all", first); err == nil {
		t.Fatal("invalid ref accepted")
	}
}
