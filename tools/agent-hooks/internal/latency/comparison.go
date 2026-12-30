package latency

import "fmt"

func (c Case) WarmFile(after string) error {
	if c.Changes && after == c.Content {
		return fmt.Errorf("%s warm-up: the formatter left %s as it was: is its program on PATH?", c.Name, c.FileName)
	}
	return nil
}

func (c Case) CheckFile(after, formatted string) error {
	if c.Reset && after != formatted {
		return fmt.Errorf("the binary left %s as %q; the warm-up left %q", c.FileName, after, formatted)
	}
	return nil
}

// SampleStatus keeps ambiguous shell statuses out of measurements. A hook can itself
// return 126 or 127, so neither status alone proves that the hook failed to launch.
func SampleStatus(code int) bool { return code >= 0 && code != 126 && code != 127 }

func CheckLogGrowth(before, after int) error {
	if after-before != 1 {
		return fmt.Errorf("binary log grew by %d lines, want exactly 1", after-before)
	}
	return nil
}

// AnswerComparison says whether comparing decoded JSON is still necessary.
type AnswerComparison int

const (
	Different AnswerComparison = iota
	Equal
	CompareJSON
)

func CompareAnswer(a, b Answer) AnswerComparison {
	if a.Exit != b.Exit || a.Stderr != b.Stderr {
		return Different
	}
	if a.Stdout == b.Stdout {
		return Equal
	}
	return CompareJSON
}
