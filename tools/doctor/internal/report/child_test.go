package report_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

func TestAnAdvisoryCheckerMayNotRaiseAnErrorOfItsOwn(t *testing.T) {
	t.Parallel()
	// The kernel checker is advisory: this repository does not ship the
	// kernel, so its ERR becomes one warning instead of failing the run.
	cases := []struct {
		name     string
		exit     int
		output   string
		accepted bool
	}{
		{"findings and the matching exit", 1, "WARN kernel-cve - CVE-2026-1 is unpatched", true},
		{"a clean run", 0, "OK   kernel-cve - no open advisory", true},
		{"an error line", 2, "ERR  kernel-cve - cannot read the advisory feed", false},
		{"an error line with a friendly exit", 0, "OK   kernel-cve - fine\nERR  kernel-cve - feed unreachable", false},
		{"nothing at all", 0, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			verdict := report.AcceptAdvisoryChild("kernel", report.ChildRun{ExitCode: c.exit, Output: c.output})
			if verdict.Accepted != c.accepted {
				t.Fatalf("accepted = %v, want %v (%+v)", verdict.Accepted, c.accepted, verdict)
			}
			if !c.accepted && verdict.Problem.Level != report.Warn {
				t.Errorf("a rejected advisory checker = %+v, want one WARN", verdict.Problem)
			}
			if verdict.Tally.Err != 0 {
				t.Errorf("an advisory checker contributed %d error(s); it may never fail the run", verdict.Tally.Err)
			}
		})
	}
}

func TestACheckerThatSpeaksForItselfKeepsItsLinesAndIsWatchedAnyway(t *testing.T) {
	t.Parallel()
	policy := report.Lenient{Name: "ai-tools", Ran: true}

	good := policy.Take(report.ChildRun{Output: "OK   rtk - one copy\nWARN headroom - two copies"})
	if len(good.Lines) != 2 || good.Tally != (report.Tally{OK: 1, Warn: 1}) {
		t.Fatalf("a healthy run = %+v, want both its lines counted", good)
	}
	if good.Problem != (report.Line{}) {
		t.Errorf("Problem = %+v, want none", good.Problem)
	}

	crashed := policy.Take(report.ChildRun{ExitCode: 1, Output: "Traceback (most recent call last):\nValueError: x"})
	if crashed.Problem.Level != report.Warn || crashed.Problem.Name != "ai-tools" {
		t.Fatalf("a crash = %+v, want one WARN named for the check", crashed.Problem)
	}
	if !strings.Contains(crashed.Problem.Detail, "ValueError: x") {
		t.Errorf("detail = %q, want the checker's last line in it", crashed.Problem.Detail)
	}

	silent := policy.Take(report.ChildRun{})
	if silent.Problem.Level != report.Warn {
		t.Errorf("a checker that printed nothing = %+v, want a WARN: nothing was verified", silent.Problem)
	}
}

func TestAnExitThatMeansAViolationWasFoundIsAnAnswer(t *testing.T) {
	t.Parallel()
	policy := report.Lenient{Name: "ollama-inspection", Ran: true, NotApplicableExit: 3, ViolationExit: 1}
	cases := []struct {
		name    string
		exit    int
		output  string
		problem bool
	}{
		{"a violation", 1, "ERR  ollama-owner - two owners", false},
		{"a clean run", 0, "OK   ollama-owner - one owner", false},
		{"a crash with the same exit", 1, "", true},
		{"another exit", 2, "ERR  ollama-owner - two owners", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			verdict := policy.Take(report.ChildRun{ExitCode: c.exit, Output: c.output})
			if got := verdict.Problem != (report.Line{}); got != c.problem {
				t.Errorf("Problem = %+v, want one: %v", verdict.Problem, c.problem)
			}
			if want := strings.Count(c.output, " - "); len(verdict.Lines) != want {
				t.Errorf("Lines = %+v, want the checker's %d", verdict.Lines, want)
			}
		})
	}
	// A checker that has no such exit is broken when it does not end with 0.
	plain := report.Lenient{Name: "ai-tools", Ran: true}.
		Take(report.ChildRun{ExitCode: 1, Output: "WARN rtk - two copies"})
	if plain.Problem.Level != report.Warn {
		t.Errorf("exit 1 of a checker that always ends with 0 = %+v, want a WARN", plain.Problem)
	}
}

func TestLinesACheckerPrintsThatCarryNoLevelAreCounted(t *testing.T) {
	t.Parallel()
	// doctor.sh drops them, so a traceback among good lines is invisible.
	verdict := report.Lenient{Name: "ai-tools", Ran: true}.Take(report.ChildRun{
		Output: "OK   rtk - one copy\n  File \"x.py\", line 3\nWARN headroom - two copies",
	})
	if len(verdict.Lines) != 2 {
		t.Fatalf("Lines = %d, want the two readable ones kept", len(verdict.Lines))
	}
	if verdict.Unreadable != 1 {
		t.Fatalf("Unreadable = %d, want 1", verdict.Unreadable)
	}
	if verdict.Problem.Level != report.Warn || !strings.Contains(verdict.Problem.Detail, "1") {
		t.Errorf("Problem = %+v, want a WARN that counts the unreadable line", verdict.Problem)
	}
}

func TestACheckerThatCannotRunAtAllSaysWhichToolIsMissing(t *testing.T) {
	t.Parallel()
	verdict := report.Lenient{Name: "ai-tools", Unavailable: "uv missing: cannot check rtk / headroom"}.
		Take(report.ChildRun{})
	if verdict.Problem.Level != report.Warn || verdict.Problem.Detail != "uv missing: cannot check rtk / headroom" {
		t.Errorf("Problem = %+v, want the missing tool named", verdict.Problem)
	}
	if len(verdict.Lines) != 0 {
		t.Errorf("Lines = %+v, want none", verdict.Lines)
	}
}

func TestACheckThisHostIsNotSubjectToSaysNothingAtAll(t *testing.T) {
	t.Parallel()
	policy := report.Lenient{Name: "ollama-inspection", Ran: true, NotApplicableExit: 3}

	quiet := policy.Take(report.ChildRun{ExitCode: 3})
	if len(quiet.Lines) != 0 || quiet.Problem != (report.Line{}) {
		t.Fatalf("a host the policy does not cover = %+v, want silence", quiet)
	}

	// Output with that exit contradicts itself: it both applies and does not.
	noisy := policy.Take(report.ChildRun{ExitCode: 3, Output: "OK   ollama - fine"})
	if noisy.Problem.Level != report.Warn {
		t.Errorf("output with the not-applicable exit = %+v, want a WARN", noisy.Problem)
	}
	if len(noisy.Lines) != 0 {
		t.Errorf("Lines = %+v, want none counted", noisy.Lines)
	}
}

func TestWhatTheStartingToolWroteIsQuotedButNeverReadAsFindings(t *testing.T) {
	t.Parallel()
	policy := report.Lenient{Name: "ai-tools", Ran: true}

	// `uv run` writes warnings of its own. They are not the checker's
	// findings, and an environment that produces one must not turn a
	// healthy check into a warning.
	healthy := policy.Take(report.ChildRun{
		Output: "OK   rtk - one copy",
		Noise:  "warning: VIRTUAL_ENV does not match the project environment",
	})
	if healthy.Unreadable != 0 || healthy.Problem != (report.Line{}) {
		t.Errorf("a healthy check beside a uv warning = %+v, want no problem", healthy)
	}

	crashed := policy.Take(report.ChildRun{ExitCode: 1, Noise: "ModuleNotFoundError: no module named x"})
	if !strings.Contains(crashed.Problem.Detail, "ModuleNotFoundError") {
		t.Errorf("Problem = %+v, want the crash quoted", crashed.Problem)
	}
}
