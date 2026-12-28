package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain lets the test binary be the scanner of a real commit-msg hook.
func TestMain(m *testing.M) {
	if os.Getenv("FORBIDDEN_TOKENS_TEST_HOOK") == "1" {
		os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// Only git knows what it takes out of a message, so each case makes a real
// commit: the hook has to refuse the word exactly when git would record it.
func TestTheHookRefusesWhatGitRecords(t *testing.T) {
	root := repository(t)
	declare(t, secret)
	commit(t, "README.md", secret+"\n", "chore: a word to take out")
	base := command(t, "rev-parse", "HEAD")
	stage(t, "README.md", "clean\n")
	template := write(t, filepath.Join(t.TempDir(), "template"), "feat: x\n\n")
	binary, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	hook := write(t, filepath.Join(root, ".git", "hooks", "commit-msg"), "#!/bin/sh\nFORBIDDEN_TOKENS_TEST_HOOK=1 exec '"+filepath.ToSlash(binary)+"' commit-msg \"$1\"\n")
	if err := os.Chmod(hook, 0o700); err != nil { //nolint:gosec // G302: git runs only an executable hook.
		t.Fatal(err)
	}

	const standard, keep = "commit.cleanup=default", "true"
	const comment, scissors = "feat: x\n\n# " + secret + "\n", "feat: x\n\n# ------------------------ >8 ------------------------\n" + secret + "\n"
	add := func(line string) string { return "printf 'text\\n" + line + "\\n' >>" }
	direct := func(message string) []string { return []string{"-m", message} }
	edited := func(message string, options ...string) []string { return append(options, "-e", "-m", message) }
	for _, c := range []struct {
		name, config, editor string
		args                 []string
		recorded             bool
		strict               bool // refused although git does not record it
	}{
		{"a comment line with -m", standard, "", direct(comment), true, false},
		{"scissors with -m", standard, "", direct(scissors), true, false},
		{"a comment line with -m, and git told to strip", "commit.cleanup=strip", "", direct(comment), false, true},
		{"a comment line in the editor", standard, add("# " + secret), nil, false, false},
		{"a text line in the editor", standard, add(secret), nil, true, false},
		{"a comment line that the editor keeps", standard, keep, edited(comment), false, false},
		{"almost the scissors, in the editor", standard, keep, edited("feat: x\n\n# --- >8 ---\n" + secret), true, false},
		{"the diff of --verbose, which a hook does not see", standard, keep, edited("feat: x", "--verbose"), false, true},
		{"the diff of commit.verbose", standard + " commit.verbose=true", keep, edited("feat: x"), false, false},
		{"the same with whitespace", "commit.cleanup=whitespace commit.verbose=1", keep, edited("feat: x"), false, false},
		{"the same with verbatim", "commit.cleanup=verbatim commit.verbose=yes", keep, edited("feat: x"), false, false},
		{"a scissors line and no diff", standard, keep, edited(scissors), true, false},
		{"the same with strip", "commit.cleanup=strip commit.verbose=false", keep, edited(scissors), true, false},
		{"the same with whitespace, no diff", "commit.cleanup=whitespace commit.verbose=0", keep, edited(scissors), true, false},
		{"the same with verbatim, no diff", "commit.cleanup=verbatim", keep, edited(scissors), true, false},
		{"strip", "commit.cleanup=strip", keep, edited(comment), false, false},
		{"whitespace", "commit.cleanup=whitespace", keep, edited(comment), true, false},
		{"verbatim", "commit.cleanup=verbatim", keep, edited(comment), true, false},
		{"above the scissors", "commit.cleanup=scissors", keep, edited(comment), true, false},
		{"below the scissors", "commit.cleanup=scissors", add(secret), edited("feat: x"), false, false},
		{"no comment, with another character", "core.commentChar=;", keep, edited(comment), true, false},
		{"a comment with another character", "core.commentChar=;", add("; " + secret), edited("feat: x"), false, false},
		{"a comment with a string", "core.commentString=//", add("// " + secret), edited("feat: x"), false, false},
		{"a comment character that git chooses", "core.commentChar=auto", keep, edited(comment + "text"), true, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			command(t, "update-ref", "HEAD", base) // the change stays staged
			var args []string
			for _, setting := range append(strings.Fields(c.config), "core.editor="+c.editor, "commit.template="+template) {
				args = append(args, "-c", setting)
			}
			args = append(append(args, "commit", "-q"), c.args...)
			out, refused := exec.Command("git", args...).CombinedOutput()
			if refused != nil {
				if !strings.Contains(string(out), " matches forbidden token #1") {
					t.Fatalf("the commit failed for another reason:\n%s", out)
				}
				command(t, append(args, "--no-verify")...)
			}
			if recorded := strings.Contains(command(t, "log", "-1", "--format=%B"), secret); recorded != c.recorded {
				t.Errorf("git recorded the word: %v, want %v", recorded, c.recorded)
			}
			if got, want := refused != nil, c.recorded || c.strict; got != want {
				t.Errorf("refused: %v, want %v\n%s", got, want, out)
			}
		})
	}
}
