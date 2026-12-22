package main

import (
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/hironow/dotfiles/tools/repo-lint/internal/rules"
)

// A snapshot reader: membership and bytes always come from the same commit.
type decisionSnapshot struct {
	files map[string]bool
	cache map[string]string
	rev   string
	git   func(...string) (string, error)
}

func newDecisionSnapshot(rev string, git func(...string) (string, error)) (*decisionSnapshot, error) {
	names, err := git("ls-tree", "-rz", "--name-only", rev, "--", "docs/adr", "docs/pdr", "docs/decision-queue.md")
	if err != nil {
		return nil, err
	}
	s := &decisionSnapshot{map[string]bool{}, map[string]string{}, rev, git}
	for name := range strings.SplitSeq(names, "\x00") {
		if name != "" {
			s.files[name] = true
		}
	}
	return s, nil
}

func (s *decisionSnapshot) blob(file string) (string, error) {
	if !s.files[file] {
		return "", nil
	}
	if text, ok := s.cache[file]; ok {
		return text, nil
	}
	text, err := s.git("cat-file", "blob", s.rev+":"+file)
	s.cache[file] = text
	return text, err
}

// checkADRSinceMain compares HEAD with the commit where it left main, so it
// reads every change that is not on main yet, however many commits hold it.
// In pull request CI that commit is the base of the synthetic merge.
func checkADRSinceMain(root string, stdout, stderr io.Writer) int {
	git := func(args ...string) (string, error) {
		// nosemgrep: dangerous-exec-command, go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
		cmd := exec.Command("git", args...) //nolint:gosec // G204: fixed Git subcommands and paths from the commit tree, no shell.
		cmd.Dir, cmd.Stderr = root, stderr
		b, err := cmd.Output()
		return string(b), err
	}
	base, err := git("merge-base", "origin/main", "HEAD")
	if err != nil {
		fmt.Fprintf(stderr, "cannot find where HEAD left origin/main; fetch its history: %v\n", err)
		return 2
	}
	code, err := compareDecisionCommits(git, strings.TrimSpace(base), stdout)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	return code
}

func compareDecisionCommits(git func(...string) (string, error), base string, stdout io.Writer) (int, error) {
	const queue = "docs/decision-queue.md"
	old, err := newDecisionSnapshot(base, git)
	if err != nil {
		return 0, err
	}
	next, err := newDecisionSnapshot("HEAD", git)
	if err != nil {
		return 0, err
	}
	changed, err := git("diff", "--name-only", "-z", "--no-renames", base, "HEAD", "--", "docs/adr", "docs/pdr", queue)
	if err != nil {
		return 0, err
	}
	if changed == "" {
		return 0, nil
	}
	paths := strings.Split(strings.TrimSuffix(changed, "\x00"), "\x00")
	before, after := map[string]string{}, map[string]string{}
	for _, file := range rules.DecisionCompanions(paths) {
		before[file], err = old.blob(file)
		if err != nil {
			return 0, err
		}
		after[file], err = next.blob(file)
		if err != nil {
			return 0, err
		}
	}
	checks := rules.PlanDecisionChecks(paths, next.files, before, after)
	q, err := next.blob(queue)
	if err != nil {
		return 0, err
	}
	code := 0
	for file, strict := range checks {
		a, err := old.blob(file)
		if err != nil {
			return 0, err
		}
		b, err := next.blob(file)
		if err != nil {
			return 0, err
		}
		// The core decides whether the record needs its index and composes
		// both validators' findings in order; the shell only fetches what it
		// asked for. An index missing from the commit arrives as "".
		var index string
		if indexPath := rules.DecisionCheckIndex(file, next.files[file]); indexPath != "" {
			index, err = next.blob(indexPath)
			if err != nil {
				return 0, err
			}
		}
		for _, message := range rules.CheckDecisionRecord(rules.RecordRevision{File: file, Before: a, After: b, Queue: q, Existed: old.files[file], Exists: next.files[file], Strict: strict}, index) {
			fmt.Fprintln(stdout, message)
			code = 1
		}
	}
	return code, nil
}
