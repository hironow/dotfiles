package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// decisionRepo is a throwaway repository: no host hooks, signing keys or network.
type decisionRepo struct {
	t    *testing.T
	root string
}

func newDecisionRepo(t *testing.T) decisionRepo {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	r := decisionRepo{t, t.TempDir()}
	r.git("init", "-q")
	return r
}

func (r decisionRepo) git(args ...string) {
	r.t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=Test", "-c", "user.email=test@example.invalid", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=" + filepath.Join(r.root, "no-hooks")}, args...)...)
	cmd.Dir = r.root
	if b, err := cmd.CombinedOutput(); err != nil {
		r.t.Fatalf("git %v: %s: %v", args, b, err)
	}
}

func (r decisionRepo) put(path, text string) {
	r.t.Helper()
	path = filepath.Join(r.root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func (r decisionRepo) commit() {
	r.t.Helper()
	r.git("add", ".")
	r.git("commit", "-qm", "fixture")
}

// gate runs the check on HEAD and wants its exit code and a part of its output.
func (r decisionRepo) gate(want int, reason string) {
	r.t.Helper()
	var stdout, stderr bytes.Buffer
	if got := checkADRSinceMain(r.root, &stdout, &stderr); got != want || !strings.Contains(stdout.String()+stderr.String(), reason) {
		r.t.Fatalf("want %d %q; got %d: %s %s", want, reason, got, stdout.String(), stderr.String())
	}
}

// Each case is one commit on top of main.
func TestDecisionCommitGate(t *testing.T) {
	r := newDecisionRepo(t)
	git, put, commit := r.git, r.put, r.commit
	gate := func(want int, reason string) {
		t.Helper()
		git("update-ref", "refs/remotes/origin/main", "HEAD^1")
		r.gate(want, reason)
	}
	const file = "docs/adr/0104-record.md"
	const q = "docs/decision-queue.md"
	const idx = "docs/adr/README.md"
	const head = "**ID:** ADR-0104\n**Title:** R\n**Status:** Proposed\n**Author:** A\n**Author-contact:** @a\n**Decision-maker:** B\n**Decision-maker-contact:** @b\n**Consultation-trace:** PR\n**Deadline:** 2027-01-01\n"
	const index = "## Index\n| 0104 | [R](./0104-record.md) | Proposed |\n"
	const pending = "## Quick reference (pending approval)\n| ADR-0104 | choose | tech | A | @a | B | @b | 2027-01-01 | Proposed | https://github.com/hironow/dotfiles/pull/800 | - | note | [source](adr/0104-record.md) |\n"
	const log = "## Decision log\n| ADR-0104 | chose | Accepted | A | @a | B | @b | 2027-01-02 | https://github.com/hironow/dotfiles/pull/800 | note | [source](adr/0104-record.md) |\n"
	put("docs/adr/0050-old.md", "# Pre-queue history\n")
	commit()
	put(file, head)
	put(idx, index)
	put(q, pending)
	commit()
	gate(0, "")
	// Sibling commits, each relative to the same valid proposal.
	git("tag", "proposal")
	for _, tc := range []struct{ name, path, text, reason string }{{"row removed", q, "## Decision log\n", "requires one queue row"}, {"wrong contact", q, strings.Replace(pending, "@a", "@z", 1), "contacts"}, {"missing PR", q, strings.Replace(pending, "https://github.com/hironow/dotfiles/pull/800", "TBD", 1), "PR"}, {"wrong source", q, strings.Replace(pending, "record.md", "other.md", 1), "source"}, {"wrong section", q, strings.Replace(pending, "Quick reference (pending approval)", "Decision log", 1), "must be in"}, {"proposal deadline only", file, strings.Replace(head, "01-01", "01-02", 1), "date"}, {"wrong index only", idx, strings.Replace(index, "Proposed", "Accepted", 1), "index status"}} {
		t.Run(tc.name, func(t *testing.T) {
			git("checkout", "-q", "--detach", "proposal")
			put(tc.path, tc.text)
			commit()
			gate(1, tc.reason)
		})
	}
	git("checkout", "-q", "--detach", "proposal")
	put(file, strings.Replace(head, "01-01", "01-02", 1))
	put(q, strings.Replace(pending, "01-01", "01-02", 1))
	commit()
	gate(0, "")
	put(file, strings.NewReplacer("Proposed", "Accepted", "Deadline", "Decided-date", "01-01", "01-02").Replace(head))
	put(q, log)
	commit()
	gate(1, "index status")
	put(idx, strings.Replace(index, "Proposed", "Accepted", 1))
	git("add", idx)
	git("commit", "--amend", "--no-edit", "-q")
	gate(0, "")
	put(q, "## Decision log\n")
	commit()
	put(q, log)
	gate(1, "requires one queue row") // uncommitted repair is not evidence about HEAD
	git("checkout", "-q", "--detach", "-f", "proposal")
	product := strings.NewReplacer("ADR-0104", "PDR-0001", "adr/0104-", "pdr/0001-", "| 0104 |", "| 0001 |", "./0104-", "./0001-")
	put(product.Replace(file), product.Replace(head))
	put("docs/pdr/README.md", product.Replace(index))
	commit()
	gate(1, "PDR-0001 requires one queue row")
	put(q, pending+product.Replace(pending))
	git("add", q)
	git("commit", "--amend", "--no-edit", "-q")
	gate(0, "")
}

func TestDecisionCommitGateReadsEveryChangeSinceMain(t *testing.T) {
	const adopted = "docs/adr/0050-old.md"
	const accepted = "**Status:** Accepted\n\nThe decision.\n"
	r := newDecisionRepo(t)
	r.put(adopted, accepted)
	r.commit()
	r.git("tag", "left-main")
	r.gate(2, "origin/main") // without main, the check cannot know what is new

	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.gate(0, "") // on main itself nothing is new

	r.put(adopted, strings.Replace(accepted, "The", "Another", 1))
	r.commit()
	r.put("notes.md", "This commit touches no record.\n")
	r.commit()
	r.gate(1, adopted) // the rewrite is in the first of the two commits

	// main adopts another record after the branch left: the branch did not delete it.
	r.git("checkout", "-q", "--detach", "left-main")
	r.put("docs/adr/0051-new.md", accepted)
	r.commit()
	r.git("update-ref", "refs/remotes/origin/main", "HEAD")
	r.git("checkout", "-q", "--detach", "left-main")
	r.put("notes.md", "This commit touches no record.\n")
	r.commit()
	r.gate(0, "")
}
