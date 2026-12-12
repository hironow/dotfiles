package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestPRCommitRange(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(stdin string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Stdin = strings.NewReader(stdin)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s: %s: %v", args[0], out, err)
		}
		return strings.TrimSpace(string(out))
	}
	git("", "init", "-q")
	git("", "config", "user.name", "Test")
	git("", "config", "user.email", "test@example.invalid")
	git("", "config", "commit.gpgsign", "false")
	git("", "config", "core.hooksPath", filepath.Join(dir, "no-hooks"))
	tree := git("", "mktree")
	commit := func(msg string, parents ...string) string {
		args := []string{"commit-tree", tree}
		for _, p := range parents {
			args = append(args, "-p", p)
		}
		return git(msg, args...)
	}
	base := commit("feat!: historical commit outside range")
	good := commit("feat(api)!: adopt v2\n\nBREAKING CHANGE: migrate to v2", base)
	side := commit("normal maintenance", base)
	merge := commit("feat!: integration merge", good, side)
	bad := commit("fix!: remove v1", merge)
	tip := commit("chore: later unrelated change", bad)
	for _, tc := range []struct {
		name, start, end string
		want             int
	}{{"merge excluded", base, merge, 0}, {"older commit checked", base, tip, 1}, {"wrong ref", "--all", tip, 2}, {"unknown commit", base, strings.Repeat("0", 40), 2}} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			if got := run(t.TempDir(), []string{"--root", dir, tc.start, tc.end}, &out); got != tc.want {
				t.Fatalf("external cwd: %d %s", got, &out)
			}
			out.Reset()
			if got := run(dir, []string{tc.start, tc.end}, &out); got != tc.want {
				t.Fatalf("exit=%d want=%d: %s", got, tc.want, &out)
			}
			if tc.want == 1 && !strings.Contains(out.String(), bad) {
				t.Fatal("missing offending commit ID")
			}
		})
	}
}
