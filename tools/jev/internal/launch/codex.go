package launch

import (
	"fmt"
	"strings"
)

// CodexAnswer is what a finished Codex run hands back to whoever asked for the
// worker: its final message on standard output, or why there is none.
type CodexAnswer struct {
	Out  string
	Err  []string
	Code int
}

// ReadCodexRun turns the end of a Codex run into the worker's answer. A run
// that failed keeps its own exit code, and what Codex said about it is shown:
// a usage limit, for one, is said nowhere else.
func ReadCodexRun(code int, stderr, message string) CodexAnswer {
	var said []string
	if reason := strings.TrimSpace(stderr); reason != "" {
		said = []string{reason}
	}
	message = strings.TrimSpace(message)
	switch {
	case code != 0:
		return CodexAnswer{Code: code, Err: append(said, fmt.Sprintf("codex exec ended with exit code %d", code))}
	case message == "":
		return CodexAnswer{Code: 1, Err: append(said, "codex exec wrote no final message")}
	default:
		return CodexAnswer{Out: message}
	}
}
