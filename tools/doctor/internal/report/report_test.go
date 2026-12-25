package report_test

import (
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

func TestALineIsWrittenWithTheLevelPaddedToFour(t *testing.T) {
	t.Parallel()
	cases := []struct {
		line report.Line
		want string
	}{
		{report.Line{Level: report.OK, Name: "git", Detail: "git version 2.56.0"}, "OK   git - git version 2.56.0"},
		{report.Line{Level: report.Warn, Name: "just", Detail: "missing"}, "WARN just - missing"},
		{report.Line{Level: report.Err, Name: "bash", Detail: "missing"}, "ERR  bash - missing"},
		{report.Line{Level: report.Info, Name: "brew", Detail: "not installed"}, "INFO brew - not installed"},
		{report.Line{Level: report.OK, Name: "zsh"}, "OK   zsh"},
	}
	for _, c := range cases {
		if got := c.line.String(); got != c.want {
			t.Errorf("String() = %q, want %q", got, c.want)
		}
	}
}

func TestALineIsReadBackAsItWasWritten(t *testing.T) {
	t.Parallel()
	for _, want := range []report.Line{
		{Level: report.OK, Name: "git", Detail: "git version 2.56.0"},
		{Level: report.Warn, Name: "mise-config", Detail: "drifted - run: just deploy"},
		{Level: report.Err, Name: "podman", Detail: "missing; run just podman-install"},
		{Level: report.Info, Name: "podman", Detail: "no machine"},
		{Level: report.OK, Name: "zsh"},
	} {
		got, ok := report.ParseLine(want.String())
		if !ok {
			t.Fatalf("ParseLine(%q) rejected a line this package wrote", want.String())
		}
		if got != want {
			t.Errorf("ParseLine(%q) = %+v, want %+v", want.String(), got, want)
		}
	}
}

func TestALineWithoutAKnownLevelIsRejected(t *testing.T) {
	t.Parallel()
	// doctor.sh drops these silently, so a child's traceback is invisible.
	for _, raw := range []string{
		"",
		"Traceback (most recent call last):",
		`  File "scripts/ai_tools_check.py", line 42, in gather`,
		"ok   git - lowercase is not a level",
		"OKAY git - not a level either",
	} {
		if line, ok := report.ParseLine(raw); ok {
			t.Errorf("ParseLine(%q) = %+v, want rejected", raw, line)
		}
	}
}

func TestTheSummaryCountsEveryLevelAndOnlyErrorsFail(t *testing.T) {
	t.Parallel()
	lines := []report.Line{
		{Level: report.OK, Name: "git"},
		{Level: report.OK, Name: "bash"},
		{Level: report.Warn, Name: "just"},
		{Level: report.Info, Name: "brew"},
	}
	tally := report.Count(lines)
	if want := (report.Tally{OK: 2, Warn: 1, Info: 1}); tally != want {
		t.Fatalf("Count() = %+v, want %+v", tally, want)
	}
	if got, want := tally.Summary(), "Doctor summary: ok=2 warn=1 err=0 info=1"; got != want {
		t.Errorf("Summary() = %q, want %q", got, want)
	}
	if got := tally.ExitCode(); got != 0 {
		t.Errorf("ExitCode() with warnings = %d, want 0", got)
	}
	failing := report.Count(append(lines, report.Line{Level: report.Err, Name: "podman"}))
	if got := failing.ExitCode(); got != 1 {
		t.Errorf("ExitCode() with an error = %d, want 1", got)
	}
}

func TestACheckerFailsOnAWarningAndOnAnError(t *testing.T) {
	t.Parallel()
	cases := []struct {
		tally report.Tally
		want  int
	}{
		{report.Tally{}, 0},
		{report.Tally{OK: 2, Info: 1}, 0},
		{report.Tally{OK: 2, Warn: 1}, 1},
		{report.Tally{OK: 2, Err: 1}, 1},
	}
	for _, c := range cases {
		if got := c.tally.CheckerExitCode(); got != c.want {
			t.Errorf("%+v.CheckerExitCode() = %d, want %d", c.tally, got, c.want)
		}
	}
}

func TestAChildIsAcceptedOnlyWhenItsExitCodeMatchesItsLines(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		exit     int
		output   string
		accepted bool
	}{
		{"an exit code without the error", 2, "WARN ca-roots - an untrusted root is still installed", false},
		{"a clean run", 0, "OK   ca-chain - every client trusts the chain", true},
		{"warnings with exit 1", 1, "OK   ca-chain - fine\nWARN ca-roots - an untrusted root is still installed", true},
		{"errors with exit 2", 2, "ERR  ca-chain - the chain is broken", true},
		{"nothing at all", 0, "", false},
		{"facts but nothing that passed", 0, "INFO ca-store - 3 stores read", false},
		{"facts beside a pass", 0, "OK   ca-chain - fine\nINFO ca-store - 3 stores read", true},
		{"warnings without the exit code", 0, "WARN ca-roots - an untrusted root is still installed", false},
		{"an error without the exit code", 1, "ERR  ca-chain - the chain is broken", false},
		{"an exit code without the warning", 1, "OK   ca-chain - fine", false},
		{"a crash after some lines", 3, "OK   ca-chain - fine", false},
		{"a traceback among the lines", 1, "WARN ca-roots - look\nTraceback (most recent call last):", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			verdict := report.AcceptChild("ca", report.ChildRun{ExitCode: c.exit, Output: c.output})
			if verdict.Accepted != c.accepted {
				t.Fatalf("AcceptChild(%q, exit %d) accepted = %v, want %v",
					c.output, c.exit, verdict.Accepted, c.accepted)
			}
		})
	}
}

func TestAnAcceptedChildContributesItsOwnLines(t *testing.T) {
	t.Parallel()
	verdict := report.AcceptChild("ca", report.ChildRun{
		ExitCode: 1,
		Output:   "OK   ca-chain - fine\nWARN ca-roots - look\nINFO ca-store - 3 stores read",
	})
	if !verdict.Accepted {
		t.Fatalf("a consistent run was rejected: %+v", verdict)
	}
	if want := (report.Tally{OK: 1, Warn: 1, Info: 1}); verdict.Tally != want {
		t.Errorf("Tally = %+v, want %+v", verdict.Tally, want)
	}
	if len(verdict.Lines) != 3 {
		t.Errorf("Lines = %d, want the child's 3", len(verdict.Lines))
	}
	if verdict.Problem != (report.Line{}) {
		t.Errorf("Problem = %+v, want none", verdict.Problem)
	}
}

func TestARejectedChildBecomesOneWarningThatSaysWhy(t *testing.T) {
	t.Parallel()
	verdict := report.AcceptChild("ca", report.ChildRun{ExitCode: 3, Output: "OK   ca-chain - fine"})
	if verdict.Accepted {
		t.Fatalf("a crash was accepted: %+v", verdict)
	}
	if len(verdict.Lines) != 0 || verdict.Tally != (report.Tally{}) {
		t.Errorf("a rejected child contributed %d lines and %+v", len(verdict.Lines), verdict.Tally)
	}
	if verdict.Problem.Level != report.Warn || verdict.Problem.Name != "ca-check" {
		t.Fatalf("Problem = %+v, want a WARN named ca-check", verdict.Problem)
	}
	if got := verdict.Problem.Detail; got == "" {
		t.Error("the warning says nothing about why the child was rejected")
	}
}

func TestAnUnreadableChildLineIsNamedInsteadOfDropped(t *testing.T) {
	t.Parallel()
	// doctor.sh drops a traceback silently; only the exit code survives.
	verdict := report.AcceptChild("ai-tools", report.ChildRun{
		ExitCode: 1,
		Output:   "WARN rtk - look\nTraceback (most recent call last):\n  File \"x.py\", line 1",
	})
	if verdict.Accepted {
		t.Fatal("a child with unreadable output was accepted")
	}
	if verdict.Unreadable != 2 {
		t.Errorf("Unreadable = %d, want the 2 lines that carry no level", verdict.Unreadable)
	}
	if got := verdict.Problem.Detail; got == "" || verdict.Problem.Name != "ai-tools-check" {
		t.Errorf("Problem = %+v, want a named warning about the unreadable lines", verdict.Problem)
	}
}

func TestABuildTooOldForThisCheckoutAsksForARebuild(t *testing.T) {
	t.Parallel()
	// A binary built before a flag existed rejects it with exactly one
	// `ERR  <name>-arguments` line and exit 2: a stale build, not a finding.
	verdict := report.AcceptChild("ca", report.ChildRun{
		ExitCode: 2,
		Output:   "ERR  ca-arguments - unknown flag --summary",
	})
	if verdict.Accepted {
		t.Fatalf("a stale build was accepted as a finding: %+v", verdict)
	}
	if !verdict.StaleBuild {
		t.Error("StaleBuild = false, want the stale build to be told apart from a finding")
	}
	if verdict.Problem.Level != report.Warn || verdict.Problem.Name != "ca-build" {
		t.Errorf("Problem = %+v, want a WARN named ca-build", verdict.Problem)
	}

	// A build that rejects a flag always ends with 2. The same line with
	// another exit code is a run that contradicts itself, and a rebuild would
	// not cure it.
	contradiction := report.AcceptChild("ca", report.ChildRun{
		ExitCode: 1,
		Output:   "ERR  ca-arguments - unknown flag --summary",
	})
	if contradiction.StaleBuild || contradiction.Problem.Name != "ca-check" {
		t.Errorf("exit 1 with the same line = %+v, want a WARN named ca-check", contradiction)
	}
}
