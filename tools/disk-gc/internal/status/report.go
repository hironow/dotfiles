// Package status decides what the report of a runner says. It reads nothing:
// the caller passes what the machine answered, and the report comes back as
// values.
package status

import "fmt"

// Level is how loud one line of the report is.
type Level int

const (
	// Note carries a fact that needs no judgement.
	Note Level = iota
	// Good says that this part works.
	Good
	// Doubt says that this part may not work, and no one can tell yet.
	Doubt
	// Broken says that this part does not work.
	Broken
)

// Line is one finding of the report.
type Line struct {
	Level Level
	Text  string
}

func note(format string, args ...any) Line  { return Line{Note, fmt.Sprintf(format, args...)} }
func good(format string, args ...any) Line  { return Line{Good, fmt.Sprintf(format, args...)} }
func doubt(format string, args ...any) Line { return Line{Doubt, fmt.Sprintf(format, args...)} }
func broken(format string, args ...any) Line {
	return Line{Broken, fmt.Sprintf(format, args...)}
}

// String renders one line the way the report shows it.
func (l Line) String() string {
	switch l.Level {
	case Good:
		return "  \033[32mOK\033[0m    " + l.Text
	case Doubt:
		return "  \033[33mWARN\033[0m  " + l.Text
	case Broken:
		return "  \033[31mFAIL\033[0m  " + l.Text
	default:
		return "        " + l.Text
	}
}

// Worst is the loudest level of a report, which says whether a reader has to
// act.
func Worst(lines []Line) Level {
	worst := Note
	for _, line := range lines {
		if line.Level > worst {
			worst = line.Level
		}
	}
	return worst
}
