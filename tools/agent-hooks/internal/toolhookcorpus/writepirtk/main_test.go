package main

import (
	"context"
	"encoding/base64"
	"errors"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/toolhookcorpus/pirtk"
)

func TestRenderPublicCorpusRejectsLocalPaths(t *testing.T) {
	// A path that is not ASCII is written escaped (pioracle.ASCIILine).
	for _, local := range []string{"/machine/work", "/machine/home", `C:\machine\home`, "/machine/\u30e6\u30fc\u30b6\u30fc"} {
		for _, field := range []string{"command", "argv", "env", "fake", "stdout", "late"} {
			t.Run(local+"/"+field, func(t *testing.T) {
				scenarios := []pirtk.Scenario{{Name: "public", Command: "git status", Env: map[string]string{}}}
				answers := []pirtk.Answer{{Command: "rtk git status"}}
				switch field {
				case "command":
					answers[0].Command = "rtk cat " + local + "/secret"
				case "argv":
					answers[0].Argv = [][]string{{"rewrite", "cat " + local + "/secret"}}
				case "env":
					scenarios[0].Env["RTK_DISABLED"] = local
				case "fake":
					scenarios[0].Fake.Version.Stdout = local
				case "stdout":
					scenarios[0].Fake.Rewrite.StdoutB64 = base64.StdEncoding.EncodeToString([]byte(local))
				case "late":
					scenarios[0].Fake.Rewrite.LateB64 = base64.StdEncoding.EncodeToString([]byte(local))
				}
				if _, err := renderPublicCorpus(nil, scenarios, answers, []string{"", local}); err == nil {
					t.Fatal("accepted a local path in the corpus")
				}
			})
		}
	}
}

func TestRenderPublicCorpusKeepsPublicAnswers(t *testing.T) {
	scenarios := []pirtk.Scenario{{Name: "public", Command: "git status", Env: map[string]string{}}}
	answers := []pirtk.Answer{{Command: "rtk git status"}}
	corpus, err := renderPublicCorpus(nil, scenarios, answers, []string{"", "/machine/work", "/machine/home"})
	if err != nil {
		t.Fatal(err)
	}
	_, entries, err := pirtk.Parse(corpus)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Scenario.Command != "git status" || entries[0].Answer.Command != "rtk git status" {
		t.Fatalf("changed the public run: %+v", entries)
	}
}

func TestMainReportsMissingNode(t *testing.T) {
	const helper = "WRITEPIRTK_TEST_MAIN"
	if os.Getenv(helper) == "1" {
		t.Setenv("PATH", "")
		main()
		return
	}

	root := t.TempDir()
	module := filepath.Join(root, "tools", "agent-hooks")
	output := filepath.Join(module, filepath.FromSlash("internal/toolhookcorpus/pi-rtk.jsonl"))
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
