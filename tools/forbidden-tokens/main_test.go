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

// repository makes a repository with one clean commit on main, works in it, and
// returns its folder. No test reads the operator's token list or git config.
func repository(t *testing.T) string {
	t.Helper()
	home, root := t.TempDir(), t.TempDir()
	config := write(t, filepath.Join(home, "gitconfig"), "")
	for name, value := range map[string]string{
		"HOME": home, "USERPROFILE": home, "XDG_CONFIG_HOME": "", "DOTFILES_FORBIDDEN_TOKENS": "", "DOTFILES_ALLOW_BINARY": "",
		"GIT_CONFIG_GLOBAL": config, "GIT_CONFIG_SYSTEM": config,
	} {
		t.Setenv(name, value)
	}
	// Inside a commit hook, git sets most of these for the real repository.
	for _, name := range []string{"DOTFILES_FORBIDDEN_TOKENS_TEXT", "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_PREFIX", "GIT_EDITOR", "GIT_CONFIG_PARAMETERS", "GIT_CONFIG_COUNT"} {
		t.Setenv(name, "")
		os.Unsetenv(name)
	}
	t.Chdir(root)
	command(t, "init", "-q", "-b", "main")
	command(t, "config", "user.email", "test@example.invalid")
	command(t, "config", "user.name", "Test")
	commit(t, "README.md", "clean\n", "chore: baseline")
	return root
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

// expect runs the command, checks its exit code and that its output has a text,
// and returns the output.
func expect(t *testing.T, code int, want string, args ...string) string {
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
	return all
}

func TestStaged(t *testing.T) {
	repository(t)
	commit(t, "old.md", "historical "+secret+"\n", "chore: old")
	declare(t, secret)
	stage(t, "old.md", "historical "+secret+"\na clean line\n")
	expect(t, 0, "OK -- staged scan clean.\n", "staged")

	stage(t, "dir/a b.md", "one\nTWO "+strings.ToUpper(secret)+"\n")
	expect(t, 1, "dir/a b.md:2 matches a forbidden token", "staged")
	command(t, "config", "diff.mnemonicPrefix", "true")
	command(t, "config", "diff.context", "5")
	expect(t, 1, "added line dir/a b.md:2 matches", "staged")
	t.Chdir("dir")
	expect(t, 1, "added line dir/a b.md:2 matches", "staged")
	t.Chdir("..")
	command(t, "reset", "-q")

	stage(t, "x-"+secret+"/名前.md", "clean\n")
	expect(t, 1, "staged path '<redacted>/名前.md' matches", "staged")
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
	commit(t, "dir/a b.md", secret+"\nclean\n"+secret+"\n", "feat: touch\n\nbody "+secret)
	expect(t, 1, "commit "+head(t)+`, file "dir/a b.md": 2`+"\n", "branch")
	expect(t, 1, "commit "+head(t)+", message: 1\n", "branch", "--base", "main")
	expect(t, 0, "OK", "branch", "--base", "HEAD")
	expect(t, 2, "rev-parse", "branch", "--base", "no-such-ref")
	expect(t, 2, "(--base)", "branch", "--base", strings.Repeat("1", 40)) // a commit that this clone does not have

	// origin/main comes first: here it already has the commit.
	command(t, "update-ref", "refs/remotes/origin/main", "HEAD")
	expect(t, 0, "OK", "branch")
	command(t, "update-ref", "-d", "refs/remotes/origin/main")
	command(t, "branch", "-q", "-D", "main")
	expect(t, 2, "pass --base REF", "branch")
}

// Another base can make the range empty, and an empty range is clean.
func TestBranchTakesNoOtherBaseForOriginMain(t *testing.T) {
	const real, fetch = "refs/remotes/origin/main", "git fetch origin main:refs/remotes/origin/main"
	repository(t)
	declare(t, secret)
	command(t, "checkout", "-q", "-b", "feat")
	commit(t, "a.md", secret+"\n", "feat: a")
	found := "commit " + head(t) + `, file "a.md": 1`
	command(t, "update-ref", real, "main")
	command(t, "update-ref", "refs/heads/main", "HEAD")
	for _, name := range []string{"refs/tags/origin/main", "refs/heads/origin/main", "refs/tags/" + real, "refs/heads/" + real} {
		command(t, "update-ref", name, "HEAD")
		expect(t, 1, found, "branch", "--require-list")
	}

	// Commits of the local main may be on no server yet.
	command(t, "update-ref", "-d", real)
	expect(t, 2, fetch, "branch", "--require-list")
	expect(t, 0, "OK", "branch")
	command(t, "update-ref", "refs/heads/main", "HEAD~1")
	command(t, "update-ref", "refs/tags/main", "HEAD")
	expect(t, 1, found, "branch")
}

const noCommit = "check-forbidden-tokens: OK -- the branch scan looked at no commit: there is none that the base does not have.\nThe text of tags is not read.\n"

// Nobody may take a range without a commit for a clean change, or a clean
// change for a clean tag.
func TestBranchSaysWhatItDidNotRead(t *testing.T) {
	const clean = "check-forbidden-tokens: OK -- branch scan clean.\nThe text of tags is not read.\n"
	repository(t)
	declare(t, secret)
	exactly := func(want string, args ...string) {
		t.Helper()
		if got := expect(t, 0, want, args...); got != want {
			t.Errorf("%q printed more than %q:\n%s", args, want, got)
		}
	}
	commit(t, "b.md", "clean\n", "chore: the tip of main")
	command(t, "update-ref", "refs/remotes/origin/main", "HEAD")
	exactly(noCommit, "branch", "--require-list")
	exactly(noCommit, "branch", "--require-list", "--head", "HEAD~1") // main has moved on
	command(t, "commit", "-q", "--allow-empty", "-m", "feat: a commit without a change")
	command(t, "tag", "-m", secret, "v1")
	exactly(clean, "branch", "--require-list")
	exactly(noCommit, "branch", "--require-list", "--base", "HEAD")
}

// CI reads a change as data: it does not check the change out.
func TestBranchScansAHeadThatIsNotCheckedOut(t *testing.T) {
	repository(t)
	declare(t, secret)
	command(t, "checkout", "-q", "-b", "feat")
	commit(t, "a.md", secret+"\n", "feat: a")
	added := command(t, "rev-parse", "HEAD")
	command(t, "checkout", "-q", "main")
	expect(t, 0, "OK", "branch")
	expect(t, 1, "commit "+added[:12]+`, file "a.md": 1`, "branch", "--base", "main", "--head", added)
	expect(t, 2, "rev-parse", "branch", "--head", "no-such-ref")
	expect(t, 2, "rev-parse", "branch", "--head", "--all")
}

// A shallow clone lacks the commits behind its oldest ones. git shows such a
// range without a word about them.
func TestBranchNeedsEveryCommitOfTheRange(t *testing.T) {
	root := repository(t)
	commit(t, "b.md", "clean\n", "chore: the tip of main")
	command(t, "checkout", "-q", "-b", "feat")
	commit(t, "a.md", secret+"\n", "feat: a")
	added := head(t)
	commit(t, "a.md", "clean\n", "fix: take it out")
	commit(t, "a.md", "clean too\n", "feat: more")
	declare(t, secret)
	for depth, want := range map[string]struct {
		code int
		text string
	}{
		"1": {2, "git fetch --unshallow"},
		"2": {2, "git fetch --unshallow"},
		"4": {1, "\n  - commit " + added + `, file "a.md": 1` + "\n"}, // cut behind the tip of main
		"9": {1, "\n  - commit " + added + `, file "a.md": 1` + "\n"}, // not cut
	} {
		t.Run(depth, func(t *testing.T) {
			clone := filepath.Join(t.TempDir(), "clone")
			command(t, "clone", "-q", "--no-local", "--no-single-branch", "--depth", depth, root, clone)
			t.Chdir(clone)
			expect(t, want.code, want.text, "branch")
		})
	}
}

func head(t *testing.T) string {
	t.Helper()
	return command(t, "rev-parse", "HEAD")[:12]
}

// What one commit adds stays public when a later one takes it out again.
func TestBranchScansEveryCommitNotOnlyTheEnds(t *testing.T) {
	for _, c := range []struct {
		name, want string
		add        func(t *testing.T)
		remove     []string
	}{
		{"a line", `file "a.md": 1`, func(t *testing.T) { commit(t, "a.md", secret+"\n", "feat: a") }, []string{"rm", "-q", "a.md"}},
		{"a file name", `file "x/<redacted>": 1`, func(t *testing.T) { commit(t, "x/b-"+secret+".md", "", "feat: a") }, []string{"rm", "-q", "-r", "x"}},
		{"a new name for an old file", `file "<redacted>": 1`, func(t *testing.T) {
			command(t, "mv", "README.md", secret+".md")
			command(t, "commit", "-q", "-m", "feat: a")
		}, []string{"mv", secret + ".md", "README.md"}},
		{"a binary", `file "logo.bin": 1`, func(t *testing.T) { commit(t, "logo.bin", "\x00\x01"+secret+"\x00", "feat: a") }, []string{"rm", "-q", "logo.bin"}},
		{"a text that git shows no diff of", `file "a.md": 1`, func(t *testing.T) {
			stage(t, ".gitattributes", "*.md -diff\n")
			commit(t, "a.md", secret+"\n", "feat: a")
		}, []string{"rm", "-q", "a.md"}},
		{"a text that the same commit calls binary", `file "a.md": 1`, func(t *testing.T) {
			stage(t, ".gitattributes", "*.md binary\n")
			commit(t, "a.md", secret+"\n", "feat: a")
		}, []string{"rm", "-q", "a.md"}},
		{"a text that an earlier commit calls binary", `file "a.md": 1`, func(t *testing.T) {
			commit(t, ".gitattributes", "*.md binary\n", "chore: attributes")
			commit(t, "a.md", secret+"\n", "feat: a")
		}, []string{"rm", "-q", "a.md"}},
		{"a name that git quotes", `file "a\tb/<redacted>": 2`, func(t *testing.T) {
			if runtime.GOOS == "windows" {
				t.Skip("Windows has no such file name")
			}
			commit(t, "a\tb/"+secret, secret+"\n", "feat: a")
		}, []string{"rm", "-q", "-r", "a\tb"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			repository(t)
			declare(t, secret)
			command(t, "checkout", "-q", "-b", "feat")
			c.add(t)
			added := head(t)
			command(t, c.remove...)
			command(t, "commit", "-q", "-m", "fix: take it out")
			expect(t, 1, "\n  - commit "+added+", "+c.want+"\n", "branch")
		})
	}
}

func TestBranchReadsLinesThatLookLikeGitsOwn(t *testing.T) {
	const lookalikes = "+++ b/x.md\n--- a/x.md\ncommit 0123456789012345678901234567890123456789\n@@ -1 +1 @@\n@@@ -1 -1 +1 @@@\n" +
		":100644 100644 aaaa bbbb M\tx.md\ndiff --git a/x.md b/x.md\n\\ No newline at end of file\n\n"
	repository(t)
	declare(t, secret)
	command(t, "checkout", "-q", "-b", "feat")
	commit(t, "a.md", lookalikes+secret, "feat: added, without a newline at the end")
	added := head(t)
	commit(t, "a.md", secret+" again\n", "feat: taken out")
	expect(t, 1, ":\n  - commit "+head(t)+`, file "a.md": 1`+"\n  - commit "+added+`, file "a.md": 1`+"\nThe", "branch")
}

// The scan stops at a line that it does not know, so it has to know all that a
// clean branch can print.
func TestBranchKnowsEveryKindOfChange(t *testing.T) {
	repository(t)
	declare(t, secret)
	long := strings.Repeat("a line\n", 20)
	commit(t, "moved.md", long, "chore: base")
	commit(t, "gone.md", "x\n", "chore: base")
	command(t, "checkout", "-q", "-b", "feat")
	object := command(t, "rev-parse", "HEAD:gone.md")
	change := func(message string, args ...string) {
		t.Helper()
		command(t, args...)
		command(t, "commit", "-q", "--allow-empty", "--allow-empty-message", "-m", message)
	}
	change("feat: executable", "update-index", "--chmod=+x", "gone.md")
	change("feat: a link", "update-index", "--cacheinfo", "120000,"+object+",gone.md")
	change("feat: a submodule in its place", "update-index", "--cacheinfo", "160000,"+command(t, "rev-parse", "HEAD")+",gone.md")
	change("feat: the next commit of the submodule", "update-index", "--cacheinfo", "160000,"+command(t, "rev-parse", "HEAD")+",gone.md")
	change("feat: gone", "rm", "-q", "--cached", "gone.md")
	command(t, "mv", "moved.md", "new name.md")
	commit(t, "new name.md", long+"more\n", "feat: moved and changed")
	commit(t, "new name.md", "all\nof it\nnew", "feat: written again")
	commit(t, "empty.md", "", "feat: an empty file")
	commit(t, "logo.bin", "\x00\x01\r\n\xff", "feat: a binary")
	commit(t, "logo.bin", "\x00\x02\n\n\n", "feat: another binary")
	commit(t, "名前 'x'.md", "\r\n\n\f\n", "feat: a name")
	change("", "rm", "-q", "-r", ".")
	change("", "status")
	expect(t, 0, "OK -- branch", "branch")
}

// The scan asks for one form of the diff, whatever the user set.
func TestBranchDoesNotDependOnTheGitConfig(t *testing.T) {
	repository(t)
	commit(t, "a.md", "one\n\n\ntwo\n", "chore: base")
	command(t, "checkout", "-q", "-b", "feat")
	commit(t, "a.md", "one "+secret+"\n\n\ntwo "+secret+"\n", "feat: a")
	changed := head(t)
	command(t, "update-index", "--add", "--cacheinfo", "160000,"+command(t, "rev-parse", "HEAD")+","+secret)
	command(t, "commit", "-q", "-m", "feat: a submodule")
	for name, value := range map[string]string{
		"diff.interHunkContext": "9", "diff.suppressBlankEmpty": "true", "diff.context": "5", "diff.submodule": "log",
		"diff.ignoreSubmodules": "all", "diff.noPrefix": "true", "diff.renames": "false", "color.ui": "always",
		"log.diffMerges": "off", "log.showSignature": "true", "format.pretty": "oneline", "diff.external": "false",
	} {
		command(t, "config", name, value)
	}
	declare(t, secret)
	expect(t, 1, ":\n  - commit "+head(t)+`, file "<redacted>": 1`+"\n  - commit "+changed+`, file "a.md": 2`+"\nThe", "branch")
}

// Both of these change only what git shows here, not what a push sends.
func TestBranchReadsWhatAPushSends(t *testing.T) {
	t.Run("a replaced commit", func(t *testing.T) {
		repository(t)
		declare(t, secret)
		command(t, "checkout", "-q", "-b", "feat")
		commit(t, "a.md", secret+"\n", "feat: a")
		clean := command(t, "commit-tree", "-m", "feat: a", "-p", "main", "main^{tree}")
		command(t, "replace", "HEAD", clean)
		expect(t, 1, "commit "+head(t)+`, file "a.md": 1`, "branch")
	})
	t.Run("messages in another encoding", func(t *testing.T) {
		repository(t)
		declare(t, "架空の語")
		command(t, "checkout", "-q", "-b", "feat")
		commit(t, "a.md", "clean\n", "feat: 架空の語")
		command(t, "config", "i18n.logOutputEncoding", "EUC-JP")
		expect(t, 1, "commit "+head(t)+", message: 1", "branch")
	})
}

// No history in common with main: every commit is new, the first one too.
func TestBranchWithoutACommonCommit(t *testing.T) {
	repository(t)
	declare(t, secret)
	command(t, "config", "log.showRoot", "false")
	command(t, "checkout", "-q", "--orphan", "feat")
	commit(t, "a.md", secret+"\n", "feat: a")
	expect(t, 1, `file "a.md": 1`, "branch")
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
	expect(t, 1, "tracked path 'docs/<redacted>' matches", "tree")
	expect(t, 1, "tracked docs/<redacted>:2 matches", "tree")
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
	expect(t, 1, "there is no list", "staged", "--require-list")
	t.Setenv("DOTFILES_FORBIDDEN_TOKENS", filepath.Join(t.TempDir(), "typo"))
	expect(t, 1, "there is no list", "tree", "--require-list")
	t.Setenv("DOTFILES_FORBIDDEN_TOKENS", "")

	home, err := os.UserHomeDir()
	if err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(home, ".config", "dotfiles", "forbidden-tokens"), secret+"\n")
	expect(t, 1, "a.md:1 matches", "staged", "--require-list", "--min-tokens", "1")
	expect(t, 1, "is too short (~/.config/dotfiles/forbidden-tokens)", "staged", "--require-list", "--min-tokens", "2")

	xdg := t.TempDir()
	write(t, filepath.Join(xdg, "dotfiles", "forbidden-tokens"), "another\n")
	t.Setenv("XDG_CONFIG_HOME", xdg)
	expect(t, 0, "OK", "staged", "--require-list")
	t.Setenv("DOTFILES_FORBIDDEN_TOKENS", t.TempDir())
	expect(t, 2, "check-forbidden-tokens: ", "staged")
}

// A host without the file, such as a CI runner, gets the list as a text. No
// message shows it, also when it is in the variable for the path by mistake.
func TestTheListCanBeTheTextOfAVariable(t *testing.T) {
	repository(t)
	stage(t, "a.md", secret+"\n")
	t.Setenv("DOTFILES_FORBIDDEN_TOKENS_TEXT", "# synthetic\r\n"+secret+"\r\nanother\r\n")
	expect(t, 1, "a.md:1 matches", "staged", "--require-list", "--min-tokens", "2")
	expect(t, 1, "is too short ($DOTFILES_FORBIDDEN_TOKENS_TEXT)", "staged", "--require-list", "--min-tokens", "3")

	declare(t, "another")
	expect(t, 0, "OK", "staged", "--require-list")
	t.Setenv("DOTFILES_FORBIDDEN_TOKENS", "")
	t.Setenv("DOTFILES_FORBIDDEN_TOKENS_TEXT", "")
	expect(t, 1, "is empty ($DOTFILES_FORBIDDEN_TOKENS_TEXT)", "staged", "--require-list", "--min-tokens", "2")

	for name, text := range map[string]string{"one line": secret, "too long for a name": strings.Repeat(secret+"\n", 1000)} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("DOTFILES_FORBIDDEN_TOKENS", text)
			var stdout, stderr strings.Builder
			code := run([]string{"staged", "--require-list"}, &stdout, &stderr)
			if all := stdout.String() + stderr.String(); code == 0 || strings.Contains(all, secret) || !strings.Contains(all, "$DOTFILES_FORBIDDEN_TOKENS") {
				t.Errorf("code = %d\n%s", code, all)
			}
		})
	}
}

// An output can reach a public log. It names each place that has a word, and is
// the same for every list: it says neither how long the list is nor which of
// its words is in the text.
func TestNoOutputTellsOneListFromAnother(t *testing.T) {
	const text = secret + " and zz-synthetic-beta\n"
	repository(t)
	command(t, "checkout", "-q", "-b", "feat")
	commit(t, "docs/"+secret+"-zz-synthetic-beta.md", text, "feat: a\n\n"+text)
	stage(t, "a.md", text)
	body, clean := write(t, "BODY", text), write(t, "CLEAN", "clean\n")
	// The whole list of findings, with what stands before and behind it.
	found := func(places ...string) string { return ":\n  - " + strings.Join(places, "\n  - ") + "\nThe" }
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"staged"}, 1, found("staged added line a.md:1 matches a forbidden token")},
		{[]string{"commit-msg", body}, 1, found("commit message line 1 matches a forbidden token")},
		{[]string{"branch"}, 1, found("commit "+head(t)+`, file "docs/<redacted>": 2`, "commit "+head(t)+", message: 1")},
		{[]string{"tree"}, 1, found("tracked path 'docs/<redacted>' matches a forbidden token", "tracked docs/<redacted>:1 matches a forbidden token")},
		{[]string{"file", body}, 1, found("BODY:1 matches a forbidden token")},
		{[]string{"commit-msg", clean}, 0, "OK -- commit-msg scan clean.\n"},
		{[]string{"branch", "--base", "HEAD"}, 0, noCommit},
		{[]string{"file", clean}, 0, "OK -- file scan clean.\n"},
		{[]string{"staged", "--require-list", "--min-tokens", "99"}, 1, "the list of forbidden tokens is too short ($DOTFILES_FORBIDDEN_TOKENS)."},
	} {
		declare(t, secret)
		one := expect(t, c.code, c.want, c.args...)
		for _, words := range [][]string{{"zz-synthetic-beta"}, {"zz-x", "zz-synthetic-beta", "zz-y", secret, "zz-z"}} {
			declare(t, words...)
			if other := expect(t, c.code, c.want, c.args...); other != one {
				t.Errorf("%q: with one word:\n%s\nwith %d words:\n%s", c.args, one, len(words), other)
			}
		}
	}
}

// Some editors put a byte order mark at the start of a file. It must neither
// hide the first word nor turn a comment into one more word.
func TestTheListMayStartWithAByteOrderMark(t *testing.T) {
	repository(t)
	stage(t, "a.md", secret+"\n")
	for name, set := range map[string]func(t *testing.T, text string){
		"a file": func(t *testing.T, text string) {
			t.Setenv("DOTFILES_FORBIDDEN_TOKENS", write(t, filepath.Join(t.TempDir(), "list"), text))
		},
		"a variable": func(t *testing.T, text string) { t.Setenv("DOTFILES_FORBIDDEN_TOKENS_TEXT", text) },
	} {
		t.Run(name, func(t *testing.T) {
			set(t, "\uFEFF"+secret+"\nanother\n")
			expect(t, 1, "a.md:1 matches", "staged", "--require-list", "--min-tokens", "2")
			set(t, "\uFEFF# synthetic\n"+secret+"\n")
			expect(t, 1, "is too short", "staged", "--require-list", "--min-tokens", "2")
		})
	}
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
