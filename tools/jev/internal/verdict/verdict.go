// Package verdict reads what a live check left behind and says what it proves.
// Values in, values out: running the hosts and reading their files is the
// shell's work.
package verdict

import (
	json "github.com/goccy/go-json"
)

// Status is one verdict.
type Status string

// The four verdicts a check can reach.
const (
	// Pass: the run proved what it set out to prove.
	Pass Status = "pass"
	// Partial: the run worked, but it could not tell the two cases apart.
	Partial Status = "partial"
	// Blocked: something outside the code under test stopped the run.
	Blocked Status = "blocked"
	// Fail: the run showed a defect.
	Fail Status = "fail"
)

// Report is one check's answer.
type Report struct {
	Status   Status
	Reason   string
	Evidence []string
}

// severity orders the verdicts, worst last. A status this does not know is as
// good as a pass, so an empty report never outranks a real one.
func severity(status Status) int {
	switch status {
	case Partial:
		return 1
	case Blocked:
		return 2
	case Fail:
		return 3
	}
	return 0
}

// Worse returns the report with the worse verdict; the first one wins a tie.
func Worse(first, second Report) Report {
	if severity(second.Status) > severity(first.Status) {
		return second
	}
	return first
}

// ExitCode is what a check's process exits with.
func ExitCode(status Status) int {
	switch status {
	case Pass:
		return 0
	case Fail:
		return 1
	case Blocked:
		return 2
	case Partial:
		return 3
	}
	return 1
}

// event is one line of a host's JSON stream. Every field is read loosely: a
// line this does not understand is skipped, never a reason to stop.
type event struct {
	Type              string `json:"type"`
	Error             any    `json:"error"`
	IsAPIErrorMessage any    `json:"isApiErrorMessage"`
	IsError           any    `json:"is_error"`
	Result            any    `json:"result"`
	Message           *struct {
		Content []block `json:"content"`
	} `json:"message"`
}

// block is one content block of a message.
type block struct {
	Type      string         `json:"type"`
	Name      string         `json:"name"`
	ID        string         `json:"id"`
	Input     map[string]any `json:"input"`
	ToolUseID string         `json:"tool_use_id"`
	IsError   any            `json:"is_error"`
	Content   any            `json:"content"`
}

// events reads the lines a host wrote. A line that is not a usable object is
// skipped: one truncated line must not stop a check.
func events(streamLines []string) []event {
	read := make([]event, 0, len(streamLines))
	for _, line := range streamLines {
		var one event
		if err := json.Unmarshal([]byte(line), &one); err != nil {
			continue
		}
		read = append(read, one)
	}
	return read
}

func isTrue(value any) bool {
	flag, ok := value.(bool)
	return ok && flag
}

func text(value any) (string, bool) {
	s, ok := value.(string)
	return s, ok
}
