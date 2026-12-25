package reconcile

import (
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// Run is one run over every place of a kind.
type Run struct {
	// Name stands in front of every line.
	Name string
	// Recipe puts right what a check found.
	Recipe string
	// Check changes nothing.
	Check bool
}

// Line is one line of the run.
func (r Run) Line(level report.Level, detail string) report.Line {
	return report.Line{Level: level, Name: r.Name, Detail: detail}
}

// Each is one line for every detail.
func (r Run) Each(level report.Level, details []string) []report.Line {
	var lines []report.Line
	for _, detail := range details {
		lines = append(lines, r.Line(level, detail))
	}
	return lines
}

// Lines say what was fixed in a place, and then what is still wrong there. No
// place is this machine as a whole.
func (r Run) Lines(place string, outcome Outcome) []report.Line {
	var lines []report.Line
	for _, fixed := range outcome.Fixed {
		lines = append(lines, r.Line(report.OK, at(place, "fixed: "+fixed)))
	}
	for _, problem := range outcome.Problems {
		detail := at(place, problem)
		if r.Check {
			detail += ": " + r.Recipe
		}
		lines = append(lines, r.Line(report.Warn, detail))
	}
	return lines
}

// Closing ends a run in which nothing is wrong. Without a place there was
// nothing to judge, and that is no pass.
func (r Run) Closing(said []report.Line, places int, summary, none string) []report.Line {
	switch {
	case report.Count(said).CheckerExitCode() != 0:
		return nil
	case places == 0:
		return []report.Line{r.Line(report.Info, none)}
	default:
		return []report.Line{r.Line(report.OK, summary)}
	}
}

func at(place, what string) string {
	return strings.TrimPrefix(place+": "+what, ": ")
}
