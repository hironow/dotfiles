package main

import "testing"

// These addresses are made up. Only the first one is on the list.
const (
	listed       = "zz-listed@private.example.invalid"
	personal     = "someone@example.com"
	hidden       = "1234567+someone@users.noreply.example.invalid"
	assistant    = "noreply@assistant.example.invalid"
	coAuthoredBy = "feat: x\n\nCo-Authored-By: Assistant <"
)

// commitBy makes an empty commit with these addresses, and returns its short id.
func commitBy(t *testing.T, author, committer, message string) string {
	t.Helper()
	t.Setenv("GIT_AUTHOR_EMAIL", author)
	t.Setenv("GIT_COMMITTER_EMAIL", committer)
	command(t, "commit", "-q", "--allow-empty", "-m", message)
	return head(t)
}

// A push publishes who made a commit. The scan names only the commit and the
// role, and only an address on the list stops it.
func TestBranchScansThePeopleOfEveryCommit(t *testing.T) {
	for _, c := range []struct{ name, author, committer, message, want string }{
		{"a personal address", personal, personal, "feat: x", ""},
		{"an address that a server hides", hidden, hidden, "feat: x", ""},
		{"a co-author", personal, hidden, coAuthoredBy + assistant + ">", ""},
		{"a listed author", listed, personal, "feat: x", ", author"},
		{"a listed committer", personal, listed, "feat: x", ", committer"},
		{"a listed co-author", personal, personal, coAuthoredBy + listed + ">", ", message: 1"},
	} {
		t.Run(c.name, func(t *testing.T) {
			repository(t)
			declare(t, "zz-other", listed)
			command(t, "update-ref", "refs/remotes/origin/main", "HEAD")
			made := commitBy(t, c.author, c.committer, c.message)
			commitBy(t, personal, personal, "feat: a later one")
			if c.want == "" {
				expect(t, 0, "OK -- branch scan clean.\n", "branch", "--require-list")
				return
			}
			expect(t, 1, ":\n  - commit "+made+c.want+"\nThe", "branch", "--require-list")
		})
	}
}

func TestBranchScansTheNamesOfPeople(t *testing.T) {
	repository(t)
	declare(t, secret)
	command(t, "checkout", "-q", "-b", "feat")
	t.Setenv("GIT_AUTHOR_NAME", "架空 "+secret)
	made := commitBy(t, personal, personal, "feat: x")
	expect(t, 1, ":\n  - commit "+made+", author\nThe", "branch")
}

// What main has is public already, and no change can take it back.
func TestBranchDoesNotJudgeThePeopleOfMain(t *testing.T) {
	root := repository(t)
	declare(t, listed)
	commitBy(t, listed, listed, coAuthoredBy+listed+">")
	command(t, "checkout", "-q", "-b", "feat")
	commitBy(t, personal, personal, "feat: clean")
	command(t, "checkout", "-q", "main")
	commitBy(t, listed, listed, "chore: a later one of main")
	command(t, "update-ref", "refs/remotes/origin/main", "HEAD")
	command(t, "checkout", "-q", "feat")
	expect(t, 0, "OK", "branch", "--require-list")
	merge(t, root, "main")
	commitBy(t, personal, personal, "chore: merge main")
	expect(t, 0, "OK", "branch", "--require-list")
}
