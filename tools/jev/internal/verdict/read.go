package verdict

import (
	json "github.com/goccy/go-json"
)

// SessionID is the session the host reported for this run, empty when it
// reported none.
func SessionID(streamLines []string) string {
	for _, line := range streamLines {
		var one struct {
			SessionID string `json:"session_id"`
		}
		if err := json.Unmarshal([]byte(line), &one); err != nil {
			continue
		}
		if one.SessionID != "" {
			return one.SessionID
		}
	}
	return ""
}

// ReadSubagent reads what one delegated run left behind: its sidecar, and the
// effort and the shell commands recorded on its requests.
func ReadSubagent(meta string, transcript []string) Subagent {
	var sidecar struct {
		AgentType string `json:"agentType"`
		Name      string `json:"name"`
	}
	if meta != "" {
		_ = json.Unmarshal([]byte(meta), &sidecar)
	}
	found := Subagent{AgentType: sidecar.AgentType, Name: sidecar.Name}
	for _, line := range transcript {
		var row struct {
			Type    string `json:"type"`
			Effort  any    `json:"effort"`
			Message *struct {
				Content []block `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			continue
		}
		if row.Type != "assistant" {
			continue
		}
		if effort, ok := row.Effort.(string); ok && effort != "" {
			found.Efforts = append(found.Efforts, effort)
		}
		if row.Message == nil {
			continue
		}
		for _, one := range row.Message.Content {
			if one.Name != "Bash" {
				continue
			}
			command, _ := one.Input["command"].(string)
			found.Commands = append(found.Commands, command)
		}
	}
	return found
}

// ReadWorkerMeta reads one record pi-subagents wrote for a worker run. The
// second result is false when the text is not a record at all.
func ReadWorkerMeta(text string) (WorkerMeta, bool) {
	var meta WorkerMeta
	if err := json.Unmarshal([]byte(text), &meta); err != nil {
		return WorkerMeta{}, false
	}
	return meta, true
}

// piEntry is one row of a Pi transcript, read loosely.
type piEntry struct {
	Message *struct {
		Role       string `json:"role"`
		StopReason string `json:"stopReason"`
		Error      any    `json:"errorMessage"`
		Content    []struct {
			Type string `json:"type"`
			Name string `json:"name"`
		} `json:"content"`
	} `json:"message"`
}

func piEntries(lines []string) []piEntry {
	read := make([]piEntry, 0, len(lines))
	for _, line := range lines {
		var entry piEntry
		if err := json.Unmarshal([]byte(line), &entry); err != nil {
			continue
		}
		read = append(read, entry)
	}
	return read
}

// SubagentCalls counts the subagent tool calls in a Pi transcript.
func SubagentCalls(lines []string) int {
	calls := 0
	for _, entry := range piEntries(lines) {
		if entry.Message == nil {
			continue
		}
		for _, part := range entry.Message.Content {
			if part.Type == "toolCall" && part.Name == "subagent" {
				calls++
			}
		}
	}
	return calls
}

// SessionErrors are the provider errors a Pi transcript recorded. Pi keeps them
// there even when it exits 0.
func SessionErrors(lines []string) []string {
	var errors []string
	for _, entry := range piEntries(lines) {
		message := entry.Message
		if message == nil || message.Role != "assistant" || message.StopReason != "error" {
			continue
		}
		if recorded, ok := message.Error.(string); ok && recorded != "" {
			errors = append(errors, recorded)
		}
	}
	return errors
}
