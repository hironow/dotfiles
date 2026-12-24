package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// secret is synthetic, never a string the guard protects. No output may hold
// it.
const secret = "zz-synthetic-alpha"

// repository makes a repository with one clean commit on main, and works in
// it. No test reads the operator's token list or git config.
func repository(t *testing.T) {
	t.Helper()
	home := t.TempDir()
	for name, value := range map[string]string{
		"HOME": home, "USERPROFILE": home, "XDG_CONFIG_HOME": "", "DOTFILES_FORBIDDEN_TOKENS": "", "DOTFILES_ALLOW_BINARY": "",
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
	} {
		t.Setenv(name, value)
	}
	// Inside a commit hook, git points these at the real repository.
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	t.Chdir(t.TempDir())
	command(t, "init", "-q", "-b", "main")
	command(t, "config", "user.email", "test@example.invalid")
	command(t, "config", "user.name", "Test")
	commit(t, "README.md", "clean\n", "chore: baseline")
}

func command(t *testing.T, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", args...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, name, text string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}

func stage(t *testing.T, name, text string) {
	t.Helper()
	command(t, "add", "-f", "--", write(t, name, text))
}

func commit(t *testing.T, name, text, message string) {
	t.Helper()
	stage(t, name, text)
	command(t, "commit", "-q", "-m", message)
}

func declare(t *testing.T, tokens ...string) string {
	t.Helper()
	list := write(t, filepath.Join(t.TempDir(), "list"), "# synthetic\n"+strings.Join(tokens, "\n")+"\n")
	t.Setenv("DOTFILES_FORBIDDEN_TOKENS", list)
	return list
}

func expect(t *testing.T, code int, want string, args ...string) {
	t.Helper()
	var stdout, stderr strings.Builder
	got := run(args, &stdout, &stderr)
	all := stdout.String() + stderr.String()
	if got != code || !strings.Contains(all, want) {
		t.Errorf("%q: code = %d, want %d with %q\n%s", args, got, code, want, all)
	}
	if strings.Contains(strings.ToLower(all), secret) {
		t.Errorf("%q printed the token:\n%s", args, all)
	}
	if (code == 0) != (stderr.String() == "") {
		t.Errorf("%q: code = %d, stderr = %q", args, got, stderr.String())
	}
}

func TestStaged(t *testing.T) {
	repository(t)
	commit(t, "old.md", "historical "+secret+"\n", "chore: old")
	declare(t, secret)
	stage(t, "old.md", "historical "+secret+"\na clean line\n")
	expect(t, 0, "OK -- staged scan clean against 1", "staged")

	stage(t, "dir/a b.md", "one\nTWO "+strings.ToUpper(secret)+"\n")
	expect(t, 1, "dir/a b.md:2 matches forbidden token #1", "staged")
	command(t, "config", "diff.mnemonicPrefix", "true")
	command(t, "config", "diff.context", "5")
	expect(t, 1, "added line dir/a b.md:2 matches", "staged")
	t.Chdir("dir")
	expect(t, 1, "added line dir/a b.md:2 matches", "staged")
	t.Chdir("..")
	command(t, "reset", "-q")

	stage(t, "x-"+secret+"/名前.md", "clean\n")
	expect(t, 1, "staged path 'x-<redacted>/名前.md' matches", "staged")
	command(t, "reset", "-q")
	command(t, "rm", "-q", "-f", "old.md")
	expect(t, 0, "OK", "staged")
}

func TestStagedReadsTheIndexNotTheWorktree(t *testing.T) {
	repository(t)
	declare(t, secret)
	stage(t, "a.md", secret+"\n")
	write(t, "a.md", "clean\n")
	expect(t, 1, "a.md:1 matches", "staged")
}

func TestStagedRefusesArtifactsAndBinariesWithoutAList(t *testing.T) {
	repository(t)
	stage(t, "tofu/plan.tfplan", "text\n")
	expect(t, 1, "refusing to stage 'tofu/plan.tfplan'", "staged")
	command(t, "reset", "-q")
	stage(t, "logo.bin", "\x00\x01")
	expect(t, 1, "'logo.bin': git reports it as binary", "staged")
	t.Setenv("DOTFILES_ALLOW_BINARY", "1")
	expect(t, 0, "token scan skipped", "staged")
}

func TestCommitMessage(t *testing.T) {
	repository(t)
	declare(t, secret)
	expect(t, 0, "OK", "commit-msg", write(t, "MSG", "feat: x\n\n# On branch "+secret+"\n"))
	expect(t, 1, "commit message line 3 matches", "commit-msg", "--min-tokens", "1", write(t, "MSG", "feat: x\n\n"+secret+"\n"))
	expect(t, 2, "absent", "commit-msg", "absent")
}

func TestBranch(t *testing.T) {
	repository(t)
	commit(t, "old.md", "x\n", "chore: historic "+secret)
	command(t, "checkout", "-q", "-b", "feat")
	commit(t, "a.md", "clean\n", "feat: clean")
	declare(t, secret)
	expect(t, 0, "OK -- branch", "branch")
	commit(t, "b.md", secret+"\n", "feat: touch\n\nbody "+secret)
	expect(t, 1, "branch added line b.md:1 matches", "branch")
	expect(t, 1, "commit message of "+command(t, "rev-parse", "HEAD")[:12]+" line 3 matches", "branch", "--base", "main")
	expect(t, 0, "OK", "branch", "--base", "HEAD")
	expect(t, 2, "rev-parse", "branch", "--base", "no-such-ref")

	// origin/main comes first: here it already has the commit.
	command(t, "update-ref", "refs/remotes/origin/main", "HEAD")
	expect(t, 0, "OK", "branch")
	command(t, "update-ref", "-d", "refs/remotes/origin/main")
	command(t, "branch", "-q", "-D", "main")
	expect(t, 0, "branch scan skipped", "branch")
}

// A git that does not work must not read as a branch without a base.
func TestBranchNeedsAWorkingGit(t *testing.T) {
	repository(t)
	declare(t, secret)
	t.Run("no repository", func(t *testing.T) {
		t.Setenv("GIT_DIR", filepath.Join(t.TempDir(), "absent"))
		expect(t, 2, "git rev-parse", "branch")
	})
	t.Run("no git", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		expect(t, 2, "git rev-parse", "branch")
	})
	t.Run("no commit behind HEAD", func(t *testing.T) {
		t.Setenv("GIT_OBJECT_DIRECTORY", t.TempDir())
		expect(t, 2, "git rev-parse", "branch")
	})
}

func TestTree(t *testing.T) {
	repository(t)
	declare(t, secret)
	commit(t, "logo.bin", "\x00"+secret, "chore: binary")
	command(t, "update-index", "--add", "--cacheinfo", "160000,"+command(t, "rev-parse", "HEAD")+",vendor/dep")
	command(t, "commit", "-q", "-m", "chore: submodule")
	write(t, "untracked.md", secret)
	write(t, "README.md", secret)
	expect(t, 0, "OK -- tree", "tree")
	command(t, "checkout", "-q", "README.md")
	commit(t, "docs/"+secret+".md", "x\r\n"+secret+"\r\n", "docs: x")
	expect(t, 1, "tracked path 'docs/<redacted>.md' matches", "tree")
	expect(t, 1, "tracked docs/<redacted>.md:2 matches", "tree")
}

func TestFile(t *testing.T) {
	repository(t)
	declare(t, secret)
	clean, leaks := write(t, "clean.md", "x\n"), write(t, "body.md", "x\n\n"+secret+"\n")
	expect(t, 0, "OK", "file", clean)
	expect(t, 1, "body.md:3 matches", "file", clean, leaks)
	expect(t, 2, "absent.md", "file", leaks, "absent.md")
}

func TestTheListIsFoundAndHeldToTheGate(t *testing.T) {
	repository(t)
	stage(t, "a.md", secret+"\n")
	expect(t, 0, "token scan skipped", "staged")
	expect(t, 1, "--require-list", "staged", "--require-list")
	t.Setenv("DOTFILES_FORBIDDEN_TOKENS", filepath.Join(t.TempDir(), "typo"))
	expect(t, 1, "--require-list", "tree", "--require-list")
	t.Setenv("DOTFILES_FORBIDDEN_TOKENS", "")

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, ".config", "dotfiles", "forbidden-tokens"), secret+"\n")
	expect(t, 1, "a.md:1 matches", "staged", "--require-list", "--min-tokens", "1")
	expect(t, 1, "the list holds 1", "staged", "--require-list", "--min-tokens", "2")

	xdg := t.TempDir()
	write(t, filepath.Join(xdg, "dotfiles", "forbidden-tokens"), "another\n")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	expect(t, 0, "OK", "staged", "--require-list")
	t.Setenv("DOTFILES_FORBIDDEN_TOKENS", t.TempDir())
	expect(t, 2, "check-forbidden-tokens: ", "staged")
}

func TestAReadableListWarnsAndStillGuards(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such file mode")
	}
	repository(t)
	if err := os.Chmod(declare(t, secret), 0o644); err != nil {
		t.Fatal(err)
	}
	stage(t, "a.md", secret+"\n")
	expect(t, 1, "should be 0600", "staged")
}

func TestUsage(t *testing.T) {
	repository(t)
	for _, args := range [][]string{nil, {"stagd"}, {"staged", "a.md"}, {"commit-msg"}, {"commit-msg", "README.md", "--require-list"}, {"tree", "x"}, {"branch", "main"}, {"file"}, {"staged", "--unknown"}} {
		expect(t, 2, "usage: forbidden-tokens", args...)
	}
	var out strings.Builder
	if code := run([]string{"staged", "--help"}, &out, &out); code != 0 || !strings.Contains(out.String(), "min-tokens") {
		t.Errorf("--help: code = %d, %q", code, out.String())
	}
}
