package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// onlyIn is why git would not work in the repository of root and nowhere else.
func onlyIn(root string) error {
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE"} {
		if _, set := os.LookupEnv(name); set {
			return errors.New(name + " is set")
		}
	}
	out, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return err
	}
	own, err := os.Stat(root)
	if err != nil {
		return err
	}
	top, err := os.Stat(strings.TrimSpace(string(out)))
	if err != nil {
		return err
	}
	if !os.SameFile(own, top) {
		return errors.New("git works in another repository")
	}
	return nil
}

// merge starts a real merge in the test's own repository, root. The test ends
// it with a commit.
func merge(t *testing.T, root string, args ...string) {
	t.Helper()
	if err := onlyIn(root); err != nil {
		t.Fatalf("no merge outside the test's own repository: %v", err)
	}
	// It fails at a conflict, so what counts is that a merge is under way.
	out, _ := exec.Command("git", append([]string{"merge", "-q", "--no-commit", "--no-ff"}, args...)...).CombinedOutput()
	if _, err := os.Stat(filepath.Join(root, ".git", "MERGE_HEAD")); err != nil {
		t.Fatalf("no merge is under way: %v\n%s", err, out)
	}
}

func TestAMergeStaysInTheTestsOwnRepository(t *testing.T) {
	root := repository(t)
	if err := onlyIn(root); err != nil {
		t.Errorf("the test's own repository: %v", err)
	}
	other := t.TempDir()
	if onlyIn(other) == nil {
		t.Error("another folder passed")
	}
	for _, name := range []string{"GIT_DIR", "GIT_WORK_TREE"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, filepath.Join(root, ".git"))
			if onlyIn(root) == nil {
				t.Errorf("%s from outside passed", name)
			}
		})
	}
	t.Chdir(other)
	if onlyIn(root) == nil {
		t.Error("a folder without a repository passed")
	}
}

// A merge is new only where it differs from every parent. The commits behind it
// count too.
func TestBranchReadsAMergeAndTheCommitsBehindIt(t *testing.T) {
	long := strings.Repeat("text\n", 2000) // git looks for a NUL only at the start of a file
	// Both sides change the first file. Only the merge has the second one.
	const both, added = "both.md", "docs/new-zz-other.md"
	for _, c := range []struct{ name, ours, theirs, file, merged, want string }{
		{"both sides kept", "base\nours\n", "base\ntheirs " + secret + "\n", both, "base\nours\ntheirs " + secret + "\n", ""},
		{"a new line", "base\nours\n", "base\ntheirs\n", both, "base\nours\nnew " + secret + "\ntheirs\n", `file "both.md": 1`},
		{"a new last line without a newline", "base\nours\n", "base\ntheirs\n", both, "base\nours\nnew " + secret, `file "both.md": 1`},
		{"the end taken out", "base\nours\n", "base\ntheirs\n", both, "base\n", ""},
		{"the end taken out, no newline anywhere", "base\nours", "base\ntheirs", both, "base", ""},
		{"the end taken out, and a new first line", "base\nours\n", "base\ntheirs\n", both, secret + "\nbase\n", `file "both.md": 1`},
		{"a new binary", "\x00ours\n", "\x00theirs\n", both, "\x00" + secret + "\n", `file "both.md": 1`},
		{"a NUL far down in a text", long + "ours\n", long + "theirs\n", both, long + "x\x00" + secret + "\n", `file "both.md": 1`},
		{"everything taken out", "ours\n", "theirs\n", both, "", ""},
		{"no conflict, and a new file with a word in its name and one in its text", "the same\n", "the same\n", added, secret + "\n", `file "docs/<redacted>": 2`},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := repository(t)
			commit(t, "both.md", "base\n", "chore: base")
			command(t, "checkout", "-q", "-b", "feat")
			commit(t, "a.md", secret+"\n", "feat: a")
			want := "\n  - commit " + head(t) + `, file "a.md": 1` + "\n"
			commit(t, "both.md", c.ours, "feat: ours")
			command(t, "checkout", "-q", "main")
			commit(t, "both.md", c.theirs, "chore: theirs, already public")
			command(t, "checkout", "-q", "feat")
			merge(t, root, "main")
			if conflict := command(t, "ls-files", "--unmerged") != ""; conflict != (c.file == both) {
				t.Fatalf("a conflict in both.md: %v", conflict)
			}
			commit(t, c.file, c.merged, "chore: merge main")
			if c.want != "" {
				want = "\n  - commit " + head(t) + ", " + c.want + want
			}
			commit(t, "both.md", "clean\n", "fix: take it out")
			declare(t, secret, "zz-other")
			expect(t, 1, ":"+want+"The", "branch") // these findings and no other
		})
	}
}

// Git names a file in conflict without a diff. Nothing of it is staged yet.
func TestStagedReadsTheIndexDuringAConflict(t *testing.T) {
	root := repository(t)
	declare(t, secret)
	command(t, "checkout", "-q", "-b", "feat")
	commit(t, "README.md", "ours\n", "feat: ours")
	command(t, "checkout", "-q", "main")
	commit(t, "README.md", "theirs\n", "chore: theirs")
	command(t, "checkout", "-q", "feat")
	merge(t, root, "main")
	expect(t, 0, "OK -- staged", "staged")
	stage(t, "a.md", secret+"\n")
	expect(t, 1, "staged added line a.md:1 matches", "staged")
}

// The parent "one" is public already, so only the merge can be at fault.
func TestBranchReadsAMergeOfThreeParents(t *testing.T) {
	for _, c := range []struct{ name, one, merged, want string }{
		{"new for all of them", "clean\n", "clean\n b/other.md\n " + secret + "\n" + secret + "\n", `file "README.md": 2`},
		{"one of them has the line", "clean\n" + secret + "\n", "clean\n" + secret + "\n", ""},
		{"one has a line, and another one is new", "clean\n" + secret + "\n", "clean\n" + secret + "\nx " + secret + "\n", `file "README.md": 1`},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := repository(t)
			for _, name := range []string{"one", "two", "feat"} {
				command(t, "checkout", "-q", "-b", name, "main")
				commit(t, name+".md", "clean\n", "feat: "+name)
			}
			command(t, "checkout", "-q", "one")
			commit(t, "README.md", c.one+"one\n", "feat: one")
			command(t, "update-ref", "refs/remotes/origin/main", "one")
			command(t, "checkout", "-q", "feat")
			merge(t, root, "one", "two")
			commit(t, "README.md", c.merged, "chore: merge both")
			if parents := strings.Fields(command(t, "rev-list", "--parents", "-1", "HEAD"))[1:]; len(parents) != 3 {
				t.Fatalf("the merge has %d parents", len(parents))
			}
			merged := head(t)
			commit(t, "README.md", "clean\n", "fix: take it out")
			declare(t, secret)
			if c.want == "" {
				expect(t, 0, "OK", "branch")
				return
			}
			expect(t, 1, ":\n  - commit "+merged+", "+c.want+"\nThe", "branch")
		})
	}
}
