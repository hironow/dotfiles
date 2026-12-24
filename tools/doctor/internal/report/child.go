package report

import (
	"fmt"
	"strings"
)

// AcceptAdvisoryChild decides about a checker whose findings are advice this
// repository cannot act on, such as the kernel's open advisories: it may warn,
// but an error of its own is a checker that did not finish, not a failing
// host (ADR-0065).
func AcceptAdvisoryChild(name string, run ChildRun) ChildVerdict {
	verdict := AcceptChild(name, run)
	if !verdict.Accepted {
		return verdict
	}
	if verdict.Tally.Err > 0 {
		verdict.Problem = Line{
			Level:  Warn,
			Name:   name + "-check",
			Detail: fmt.Sprintf("checker did not finish consistently (exit %d); its evidence is unverified", run.ExitCode),
		}
		return verdict.rejected()
	}
	return verdict
}

// Lenient is a checker that counts its own findings and whose exit code only
// says whether it ran. doctor takes its lines as they come and watches for the
// run that produced none.
type Lenient struct {
	Name string
	// Ran is false when the tool that would start the checker is missing;
	// then Unavailable says which one.
	Ran         bool
	Unavailable string
	// NotApplicableExit is the exit code with which this checker says the
	// host is outside its policy. It must print nothing with it. Zero means
	// the checker has no such answer.
	NotApplicableExit int
	// ViolationExit is the exit code with which this checker says it ran and
	// found an error. With at least one line it is an answer, not a crash.
	// Zero means the checker ends with 0 whatever it found.
	ViolationExit int
}

// Take reads one run of a lenient checker.
func (l Lenient) Take(run ChildRun) ChildVerdict {
	if !l.Ran {
		return ChildVerdict{Problem: Line{Level: Warn, Name: l.Name, Detail: l.Unavailable}}
	}
	lines, unreadable := ParseLines(run.Output)
	if l.NotApplicableExit != 0 && run.ExitCode == l.NotApplicableExit {
		if strings.TrimSpace(run.Output) == "" {
			return ChildVerdict{Accepted: true}
		}
		return ChildVerdict{Problem: Line{
			Level:  Warn,
			Name:   l.Name,
			Detail: fmt.Sprintf("checker printed output with its not-applicable exit %d; configuration unverified", run.ExitCode),
		}}
	}
	verdict := ChildVerdict{Accepted: true, Lines: lines, Tally: Count(lines), Unreadable: unreadable}
	answered := run.ExitCode == 0 || run.ExitCode == l.ViolationExit
	switch {
	case !answered || len(lines) == 0:
		verdict.Problem = Line{
			Level:  Warn,
			Name:   l.Name,
			Detail: fmt.Sprintf("check did not run (exit %d): %s", run.ExitCode, lastLine(run.Output+"\n"+run.Noise)),
		}
	case unreadable > 0:
		verdict.Problem = Line{
			Level: Warn,
			Name:  l.Name,
			Detail: fmt.Sprintf("%d line(s) of the checker's output carry no level; look at them before believing the rest",
				unreadable),
		}
	}
	return verdict
}

func lastLine(output string) string {
	trimmed := strings.TrimSpace(strings.ReplaceAll(output, "\r\n", "\n"))
	if trimmed == "" {
		return "(no output)"
	}
	parts := strings.Split(trimmed, "\n")
	return strings.TrimSpace(parts[len(parts)-1])
}
