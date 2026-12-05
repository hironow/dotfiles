package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/pipath/pioracle"
)

func TestRenderPublicCorpusRejectsLocalAnswers(t *testing.T) {
	cases := []pioracle.Case{{Path: "x", Cwd: "/w", Home: "/home/user"}}
	privatePaths := []string{"/machine/work", "/machine/home"}
	for _, path := range []string{"/machine/work/x", "/machine/home/x", "/w/prefix/machine/home/x"} {
		t.Run(path, func(t *testing.T) {
			answers := []pioracle.Answer{{Resolved: &path}}
			if _, err := renderPublicCorpus(cases, answers, privatePaths); err == nil {
				t.Fatal("accepted an answer containing a local directory")
			}
		})
	}
	answers := []pioracle.Answer{{Error: "error at /machine/work"}}
	if _, err := renderPublicCorpus(cases, answers, privatePaths); err == nil {
		t.Fatal("accepted an error containing a local directory")
	}
}

func TestRenderPublicCorpusKeepsMadeUpPaths(t *testing.T) {
	cases := []pioracle.Case{{Path: "x", Cwd: "/w", Home: "/home/user"}}
	path := "/w/x"
	answers := []pioracle.Answer{{Resolved: &path}}
	corpus, err := renderPublicCorpus(cases, answers, []string{"", "/machine/work", "/machine/home"})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := pioracle.Parse(corpus)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Resolved == nil || *entries[0].Resolved != path {
		t.Fatalf("changed the public answer: %+v", entries)
	}
}

func TestMainReportsMissingNode(t *testing.T) {
	const helper = "WRITECORPUS_TEST_MAIN"
	if os.Getenv(helper) == "1" {
		t.Setenv("PATH", "")
		main()
		return
	}

	root := t.TempDir()
	module := filepath.Join(root, "tools", "agent-hooks")
	output := filepath.Join(module, filepath.FromSlash("internal/pipath/corpus.jsonl"))
	if err := os.MkdirAll(filepath.Dir(output), 0o700); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	// Only the test binary runs: an empty PATH stops discovery before the oracle.
	cmd := exec.CommandContext(ctx, self, "-test.run=^TestMainReportsMissingNode$")
	cmd.Dir = module
	cmd.Env = []string{
		helper + "=1", "PATH=", "HOME=" + root, "USERPROFILE=" + root,
		"XDG_CONFIG_HOME=" + root, "XDG_CACHE_HOME=" + root, "XDG_STATE_HOME=" + root,
		"TMPDIR=" + root, "TEMP=" + root, "TMP=" + root,
	}
	_, err = cmd.Output()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 1 || ctx.Err() != nil {
		t.Fatalf("missing node: got %v; want exit 1", err)
	}
	if !strings.HasPrefix(string(exit.Stderr), "no node on PATH:") {
		t.Fatal("missing node was not reported on stderr")
	}
	if _, err := os.Stat(output); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("expected no corpus after discovery failed")
	}
}

func TestPrivateDirectoriesReportsUnresolvedHome(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("HOME", filepath.Join(root, "missing"))
	want := os.ErrNotExist
	if _, err := user.Current(); err != nil {
		// Account lookup precedes resolving HOME. Preserve that failure too.
		want = err
	}
	if _, err := privateDirectories(); !errors.Is(err, want) {
		t.Errorf("privateDirectories error = %v, want %v", err, want)
	}
}
