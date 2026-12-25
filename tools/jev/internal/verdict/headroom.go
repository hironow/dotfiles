package verdict

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
)

// The markers the live check writes into its prompts, so a request can be told
// apart in the proxy's log.
const (
	Main   = "JEV-HEADROOM-MAIN"
	Worker = "JEV-HEADROOM-WORKER"
	Codex  = "JEV-HEADROOM-CODEX"
	Rtk    = "JEV-HEADROOM-RTK"
)

// codexLimit matches the Codex runner's own "stopped by a limit" message.
func codexLimit() *regexp.Regexp {
	return regexp.MustCompile(`(?i)usage limit|rate limit|\b429\b`)
}

// Message is one message of a request the proxy logged.
type Message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// Row is one request the proxy logged. A Codex request is logged without its
// messages, but with its client in the tags.
type Row struct {
	Tags            map[string]any `json:"tags"`
	RequestMessages []Message      `json:"request_messages"`
	hasMessages     bool
}

// ReadRows reads the proxy's log. A line that is not a usable object is
// skipped; a row whose fields have another shape is kept, and only those
// fields are ignored.
func ReadRows(lines []string) []Row {
	rows := make([]Row, 0, len(lines))
	for _, line := range lines {
		var shape struct {
			Tags     json.RawMessage `json:"tags"`
			Messages json.RawMessage `json:"request_messages"`
		}
		if err := json.Unmarshal([]byte(line), &shape); err != nil {
			continue
		}
		var row Row
		if err := json.Unmarshal(shape.Tags, &row.Tags); err != nil {
			row.Tags = nil
		}
		if strings.HasPrefix(strings.TrimSpace(string(shape.Messages)), "[") {
			row.hasMessages = true
			if err := json.Unmarshal(shape.Messages, &row.RequestMessages); err != nil {
				row.RequestMessages = nil
			}
		}
		rows = append(rows, row)
	}
	return rows
}

// Requests are the messages of every logged request that carries them.
func Requests(rows []Row) [][]Message {
	var requests [][]Message
	for _, row := range rows {
		if row.hasMessages {
			requests = append(requests, row.RequestMessages)
		}
	}
	return requests
}

// FirstUserText is the text of the first message the user sent.
func FirstUserText(messages []Message) string {
	for _, message := range messages {
		if message.Role != "user" {
			continue
		}
		switch content := message.Content.(type) {
		case string:
			return content
		case []any:
			parts := make([]string, 0, len(content))
			for _, part := range content {
				if object, ok := part.(map[string]any); ok {
					parts = append(parts, fmt.Sprint(object["text"]))
				}
			}
			return strings.Join(parts, " ")
		}
		return ""
	}
	return ""
}

// AnalyzeHeadroom is the verdict of the Claude Code routing check: did the
// session and the worker it launched both go through the proxy?
func AnalyzeHeadroom(streamLines []string, records []launch.Record, proxied [][]Message) Report {
	if HasProviderLimit(streamLines) {
		return Report{Blocked, "a Claude usage limit stopped the check", nil}
	}
	if IsLoggedOut(streamLines) {
		return Report{Blocked, "Claude Code is not logged in or its login expired (run claude, then /login)", nil}
	}
	main, worker := 0, 0
	for _, messages := range proxied {
		text := FirstUserText(messages)
		if strings.Contains(text, Main) {
			main++
		} else if strings.Contains(text, Worker) {
			worker++
		}
	}
	var rewrites []launch.Record
	for _, record := range records {
		if record.Kind == "" {
			rewrites = append(rewrites, record)
		}
	}
	evidence := []string{fmt.Sprintf("proxied requests: %d (session %d, worker %d)", len(proxied), main, worker)}
	for _, record := range rewrites {
		evidence = append(evidence, fmt.Sprintf("hook: %s -> %s (%s)", record.From, record.To, record.Effort))
	}
	switch {
	case len(rewrites) == 0 && !usedTool(streamLines, "Agent", "Task"):
		return Report{Blocked, "the model launched no worker; rerun", evidence}
	case main == 0:
		return Report{Fail, "no request of the session reached the proxy", evidence}
	case len(rewrites) == 0:
		return Report{Fail, "the worker hook recorded no rewrite for the launch", evidence}
	case worker == 0:
		return Report{Fail, "the worker's requests did not go through the proxy", evidence}
	}
	return Report{Pass, "the session and its worker both went through headroom", evidence}
}

// AnalyzeCodexRun is the verdict of the Codex check: the runner's own result
// and the proxy's log. The runner's wording is never read for the routing:
// only the proxy's record says where the request went.
func AnalyzeCodexRun(returnCode int, final, stderr string, rows []Row) Report {
	if returnCode != 0 && codexLimit().MatchString(stderr) {
		return Report{Blocked, "a Codex usage limit stopped the check", nil}
	}
	hits := 0
	for _, row := range rows {
		if isCodexRow(row) {
			hits++
		}
	}
	evidence := []string{fmt.Sprintf("proxied requests: %d (Codex worker %d)", len(rows), hits)}
	if returnCode != 0 || strings.TrimSpace(final) == "" {
		return Report{Fail, fmt.Sprintf("the Codex runner failed (exit %d) or wrote no final message", returnCode), evidence}
	}
	if hits == 0 {
		return Report{Fail, "the Codex worker's requests did not go through the proxy", evidence}
	}
	return Report{Pass, "the Codex worker went through headroom", evidence}
}

func isCodexRow(row Row) bool {
	if client, ok := row.Tags["client"].(string); ok && client == "codex" {
		return true
	}
	return row.hasMessages && strings.Contains(FirstUserText(row.RequestMessages), Codex)
}

// RtkCommands reads rtk's count of commands in one directory, from
// `rtk gain -p --format json`. The second result says whether it could be read.
func RtkCommands(out string) (int, bool) {
	var answer struct {
		Summary *struct {
			TotalCommands *int `json:"total_commands"`
		} `json:"summary"`
	}
	if err := json.Unmarshal([]byte(out), &answer); err != nil {
		return 0, false
	}
	if answer.Summary == nil || answer.Summary.TotalCommands == nil {
		return 0, false
	}
	return *answer.Summary.TotalCommands, true
}

// AnalyzeRtk is the verdict of the rtk check: one session through the proxy,
// and its shell commands through rtk.
func AnalyzeRtk(streamLines []string, proxied [][]Message, rtkCommands int) Report {
	if HasProviderLimit(streamLines) {
		return Report{Blocked, "a Claude usage limit stopped the check", nil}
	}
	if IsLoggedOut(streamLines) {
		return Report{Blocked, "Claude Code is not logged in or its login expired (run claude, then /login)", nil}
	}
	session := 0
	for _, messages := range proxied {
		if strings.Contains(FirstUserText(messages), Rtk) {
			session++
		}
	}
	evidence := []string{
		fmt.Sprintf("proxied requests: %d (session %d)", len(proxied), session),
		"rtk commands in the session's dir: " + shownCount(rtkCommands),
	}
	switch {
	case !usedTool(streamLines, "Bash"):
		return Report{Blocked, "the model ran no Bash command; rerun", evidence}
	case rtkCommands == Unknown:
		return Report{Blocked, "rtk's count could not be read", evidence}
	case session == 0:
		return Report{Fail, "no request of the session reached the proxy", evidence}
	case rtkCommands == 0:
		return Report{Fail, "the Bash command did not go through rtk", evidence}
	}
	return Report{Pass, "the session went through headroom and its Bash through rtk", evidence}
}

func shownCount(count int) string {
	if count == Unknown {
		return "none"
	}
	return strconv.Itoa(count)
}

func usedTool(streamLines []string, names ...string) bool {
	for _, one := range events(streamLines) {
		if one.Message == nil {
			continue
		}
		for _, b := range one.Message.Content {
			if b.Type == "tool_use" && contains(names, b.Name) {
				return true
			}
		}
	}
	return false
}
