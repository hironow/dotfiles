// Package report holds the doctor line protocol: how a finding is written,
// how a line is read back, how lines are counted, and when a child tool's
// output may be believed.
//
// Every doctor and every checker prints `LEVEL name - detail`, with the level
// padded to four. WARN means the operator should look or act on this host;
// INFO is a caveat or a fact, shown but never a failure and never a pass.
// doctor exits 1 when it printed an error, and a checker exits 1 when it
// printed a warning or an error.
//
// The package is pure: values in, values and lines out.
package report

import (
	"fmt"
	"strings"
)

// Level is the first word of a line.
type Level int

const (
	OK Level = iota
	Warn
	Err
	Info
)

func (l Level) String() string {
	switch l {
	case OK:
		return "OK"
	case Warn:
		return "WARN"
	case Err:
		return "ERR"
	default:
		return "INFO"
	}
}

func levelOf(word string) (Level, bool) {
	for _, level := range []Level{OK, Warn, Err, Info} {
		if level.String() == word {
			return level, true
		}
	}
	return OK, false
}

// Line is one finding.
type Line struct {
	Level  Level
	Name   string
	Detail string
}

func (l Line) String() string {
	if l.Detail == "" {
		return fmt.Sprintf("%-4s %s", l.Level, l.Name)
	}
	return fmt.Sprintf("%-4s %s - %s", l.Level, l.Name, l.Detail)
}

// ParseLine reads a line back. A line that does not start with a level is
// rejected rather than guessed at: the callers count what they could not read.
func ParseLine(raw string) (Line, bool) {
	word, rest, _ := strings.Cut(raw, " ")
	level, known := levelOf(word)
	if !known {
		return Line{}, false
	}
	name, detail, _ := strings.Cut(strings.TrimSpace(rest), " - ")
	if name == "" {
		return Line{}, false
	}
	return Line{Level: level, Name: name, Detail: detail}, true
}

// ParseLines reads every line of a tool's output, and says how many carried
// no level.
func ParseLines(output string) (lines []Line, unreadable int) {
	for _, raw := range strings.Split(strings.ReplaceAll(output, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(raw) == "" {
			continue
		}
		line, ok := ParseLine(raw)
		if !ok {
			unreadable++
			continue
		}
		lines = append(lines, line)
	}
	return lines, unreadable
}

// Tally counts the lines of a run.
type Tally struct {
	OK   int
	Warn int
	Err  int
	Info int
}

func Count(lines []Line) Tally {
	var tally Tally
	for _, line := range lines {
		switch line.Level {
		case OK:
			tally.OK++
		case Warn:
			tally.Warn++
		case Err:
			tally.Err++
		case Info:
			tally.Info++
		}
	}
	return tally
}

func (t Tally) Add(other Tally) Tally {
	return Tally{OK: t.OK + other.OK, Warn: t.Warn + other.Warn, Err: t.Err + other.Err, Info: t.Info + other.Info}
}

func (t Tally) Summary() string {
	return fmt.Sprintf("Doctor summary: ok=%d warn=%d err=%d info=%d", t.OK, t.Warn, t.Err, t.Info)
}

// ExitCode is doctor's own: an error fails the run, a warning does not.
func (t Tally) ExitCode() int {
	if t.Err > 0 {
		return 1
	}
	return 0
}

// CheckerExitCode is what a checker returns from its `--check`: a warning
// fails it too, so the caller sees that this host needs attention.
func (t Tally) CheckerExitCode() int {
	if t.Err > 0 || t.Warn > 0 {
		return 1
	}
	return 0
}

// ChildRun is what a child tool left behind.
type ChildRun struct {
	ExitCode int
	// Output is where the child speaks its findings. Every line of it is
	// read, and a line without a level is counted as unreadable.
	Output string
	// Noise is what the child, or the tool that started it, wrote beside
	// its findings. It is never read as findings; it is quoted only when
	// the run failed, so a crash can be seen.
	Noise string
}

// ChildVerdict says whether the child's lines may be believed.
type ChildVerdict struct {
	Accepted   bool
	Lines      []Line
	Tally      Tally
	Unreadable int
	StaleBuild bool
	// Problem is the single line to print instead of the child's own, when
	// the child was not believed.
	Problem Line
}

// AcceptChild decides whether a child's output may enter the report.
//
// A crash, an empty result, an unreadable line or an exit code that does not
// match the findings must not launder a partial success into a pass. The
// child's own contract is: exit 0 with at least one OK and no warning or
// error, exit 1 with at least one warning and no error, or exit 2 with at
// least one error.
func AcceptChild(name string, run ChildRun) ChildVerdict {
	lines, unreadable := ParseLines(run.Output)
	tally := Count(lines)
	verdict := ChildVerdict{Lines: lines, Tally: tally, Unreadable: unreadable}

	if staleBuild(run.ExitCode, lines, unreadable) {
		verdict.StaleBuild = true
		verdict.Problem = Line{
			Level:  Warn,
			Name:   name + "-build",
			Detail: fmt.Sprintf("the %s build does not support this checkout -- run: just %s-doctor-build", name, name),
		}
		return verdict.rejected()
	}
	if unreadable > 0 {
		verdict.Problem = Line{
			Level: Warn,
			Name:  name + "-check",
			Detail: fmt.Sprintf("%d line(s) of the checker's output carry no level; its findings are unverified",
				unreadable),
		}
		return verdict.rejected()
	}
	if !consistent(run.ExitCode, tally) {
		verdict.Problem = Line{
			Level:  Warn,
			Name:   name + "-check",
			Detail: fmt.Sprintf("checker did not finish consistently (exit %d); its findings are unverified", run.ExitCode),
		}
		return verdict.rejected()
	}
	verdict.Accepted = true
	return verdict
}

func (v ChildVerdict) rejected() ChildVerdict {
	v.Accepted = false
	v.Lines = nil
	v.Tally = Tally{}
	return v
}

func consistent(exitCode int, tally Tally) bool {
	switch exitCode {
	case 0:
		return tally.OK > 0 && tally.Warn == 0 && tally.Err == 0
	case 1:
		return tally.Warn > 0 && tally.Err == 0
	case 2:
		return tally.Err > 0
	default:
		return false
	}
}

// staleBuild tells a build that is older than this checkout from a finding: a
// binary that does not know a flag rejects it with exactly one
// `ERR  <name>-arguments` line and exit 2, before it ever looks at this host.
func staleBuild(exitCode int, lines []Line, unreadable int) bool {
	if exitCode != 2 || unreadable > 0 || len(lines) != 1 {
		return false
	}
	only := lines[0]
	return only.Level == Err && strings.HasSuffix(only.Name, "-arguments")
}
