package machine

import (
	"fmt"
	"strings"
)

// Answer is what a tool of this machine said when doctor ran it.
type Answer struct {
	// Found is false for a tool that is not on this machine. Its exit code
	// is then no zero, and Stderr says why it was not found.
	Found    bool
	ExitCode int
	Stdout   string
	Stderr   string
}

// Worked says that the tool ran and did not fail.
func (a Answer) Worked() bool { return a.Found && a.ExitCode == 0 }

// Said is the first line of the answer of a tool that worked.
func (a Answer) Said() string {
	if !a.Worked() {
		return ""
	}
	return firstLine(a.Stdout)
}

// Failure is what a tool that failed said about it. Its error comes before
// what it had already printed.
func (a Answer) Failure() string {
	return fmt.Sprintf("exit %d: %s", a.ExitCode, firstLine(a.Stderr+"\n"+a.Stdout))
}

// Combined is both streams: a tool writes its findings to stdout, but a crash
// often lands on stderr.
func (a Answer) Combined() string {
	if a.Stderr == "" {
		return a.Stdout
	}
	if a.Stdout == "" {
		return a.Stderr
	}
	return a.Stdout + "\n" + a.Stderr
}

// Tool reads the answer to `--version`. Only the first line is kept: a tool
// that answers in several lines would print a finding that cannot be read
// back.
func (a Answer) Tool() Tool {
	if !a.Found {
		return Tool{}
	}
	if !a.Worked() {
		return Tool{Found: true, Failure: a.Failure()}
	}
	return Tool{Found: true, Version: firstLine(a.Combined())}
}

// Lines splits a text at its line ends, those of Windows too.
func Lines(text string) []string {
	return strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}

func firstLine(text string) string { return strings.TrimSpace(Lines(strings.TrimSpace(text))[0]) }
