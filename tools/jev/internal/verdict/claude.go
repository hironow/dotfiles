package verdict

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
)

// SessionEffort is the effort the live check runs its session at. A "high"
// recorded on a worker can then only come from Jev's pick.
const SessionEffort = "medium"

// Subagent is what one delegated run left behind.
type Subagent struct {
	AgentType string
	// Name is set for a teammate (a named spawn), empty for a plain worker.
	Name string
	// Efforts is the effort recorded on each of its requests.
	Efforts []string
	// Commands are the shell commands it ran.
	Commands []string
}

// providerLimit matches the CLI's own "you hit your limit" result.
func providerLimit() *regexp.Regexp {
	return regexp.MustCompile(`^You've hit your ((weekly|daily|session|5-hour) )?limit\b`)
}

// loggedOut matches the CLI's own "no login" result.
func loggedOut() *regexp.Regexp {
	return regexp.MustCompile(`^(Not logged in\b|Failed to authenticate: OAuth session expired)`)
}

// rejectedKey matches Claude Code's diagnostic for a hook output it did not
// understand, and not words quoted inside an accepted payload.
func rejectedKey() *regexp.Regexp {
	return regexp.MustCompile(`^(.*?\[(DEBUG|ERROR)\]\s+)?Hook (JSON )?output[^\n{}]*` +
		`\bunrecognized key(s|\(s\))?( in object| \(ignored\))?:\s*` +
		`(["']?\w+["']?,\s*)*["']?updatedInput["']?(\s*[,.]|$)`)
}

// agentTypeNotFound matches Claude Code answering a delegated call itself.
func agentTypeNotFound() *regexp.Regexp {
	return regexp.MustCompile(`(?i)Agent type\b.*\bnot found`)
}

// HasProviderLimit says whether the provider stopped the run. Only the CLI's
// own error fields are read, never text it quoted from the user or a tool.
func HasProviderLimit(streamLines []string) bool {
	limit := providerLimit()
	for _, one := range events(streamLines) {
		if one.Type == "assistant" && one.Error == "rate_limit" {
			// The stream may omit the transcript-only marker. When it is there
			// it must be a real boolean, not a string or an ordinary message.
			if one.IsAPIErrorMessage == nil || isTrue(one.IsAPIErrorMessage) {
				return true
			}
		}
		if one.Type == "result" && isTrue(one.IsError) {
			if result, ok := text(one.Result); ok && limit.MatchString(result) {
				return true
			}
		}
	}
	return false
}

// IsLoggedOut says whether the CLI ended before any request because it has no
// login. Nothing was tested, so this is not a defect.
func IsLoggedOut(streamLines []string) bool {
	out := loggedOut()
	for _, one := range events(streamLines) {
		if one.Type != "result" || !isTrue(one.IsError) {
			continue
		}
		if result, ok := text(one.Result); ok && out.MatchString(result) {
			return true
		}
	}
	return false
}

// CodexAgentMissing says whether Claude Code answered the Codex call itself
// with "not found": the Codex plugin is not installed here, so that path
// cannot be checked.
func CodexAgentMissing(streamLines []string) bool {
	notFound := agentTypeNotFound()
	calls := map[string]bool{}
	for _, one := range events(streamLines) {
		if one.Message == nil {
			continue
		}
		for _, b := range one.Message.Content {
			switch {
			case b.Type == "tool_use" && (b.Name == "Agent" || b.Name == "Task"):
				kind, _ := b.Input["subagent_type"].(string)
				if strings.HasSuffix(kind, "codex-rescue") {
					calls[b.ID] = true
				}
			case b.Type == "tool_result" && calls[b.ToolUseID] && isTrue(b.IsError):
				if notFound.MatchString(resultText(b.Content)) {
					return true
				}
			}
		}
	}
	return false
}

func resultText(content any) string {
	switch typed := content.(type) {
	case string:
		return typed
	case []any:
		parts := make([]string, 0, len(typed))
		for _, part := range typed {
			if object, ok := part.(map[string]any); ok {
				parts = append(parts, fmt.Sprint(object["text"]))
			}
		}
		return strings.Join(parts, " ")
	}
	return ""
}

// AnalyzeClaude is the verdict of the Claude Code check: the worse of what the
// workers proved and, when the run included one, what the Codex worker proved.
func AnalyzeClaude(streamLines []string, records []launch.Record, subagents []Subagent,
	debugLog string, expectCodex bool,
) Report {
	workerRecords := make([]launch.Record, 0, len(records))
	for _, record := range records {
		if record.Kind == "" {
			workerRecords = append(workerRecords, record)
		}
	}
	workerSubagents := subagents
	if expectCodex {
		workerSubagents = nil
		for _, one := range subagents {
			if !strings.HasSuffix(one.AgentType, "codex-rescue") {
				workerSubagents = append(workerSubagents, one)
			}
		}
	}
	report := analyzeWorker(streamLines, workerRecords, workerSubagents, debugLog)
	if !expectCodex {
		return report
	}
	codex := analyzeCodexWorker(records, subagents,
		HasProviderLimit(streamLines) || report.Status == Blocked,
		CodexAgentMissing(streamLines))
	worse := Worse(report, codex)
	if report.Status == Pass {
		// Say what the workers proved even when the Codex half falls short.
		worse.Reason = report.Reason + "; " + codex.Reason
	}
	return Report{
		Status:   worse.Status,
		Reason:   worse.Reason,
		Evidence: append(append([]string{}, report.Evidence...), codex.Evidence...),
	}
}

func analyzeWorker(streamLines []string, records []launch.Record, subagents []Subagent, debugLog string) Report {
	limited := HasProviderLimit(streamLines)
	rejected := rejectedKey()
	for _, line := range strings.Split(debugLog, "\n") {
		if rejected.MatchString(strings.TrimRight(line, "\r")) {
			return Report{Fail, "Claude Code rejected the hook output schema for updatedInput (see the debug log)", nil}
		}
	}
	if len(records) == 0 {
		if IsLoggedOut(streamLines) {
			return Report{Blocked, "Claude Code is not logged in or its login expired (run claude, then /login); nothing was verified", nil}
		}
		if limited {
			return Report{Blocked, "Claude usage limit; no rewrite could be verified", nil}
		}
		return Report{Fail, "the hook never recorded a rewrite: it did not run, or Jev gave no answer", nil}
	}
	record := records[len(records)-1]
	target, want := record.To, record.Effort
	var plain, named, matched []Subagent
	for _, one := range subagents {
		if one.Name == "" {
			plain = append(plain, one)
			if one.AgentType == target {
				matched = append(matched, one)
			}
		} else {
			named = append(named, one)
		}
	}
	if len(matched) == 0 {
		if limited && len(plain) == 0 {
			return Report{Blocked, "Claude usage limit; no plain worker executed", nil}
		}
		ran := sorted(kinds(plain))
		what := "nothing"
		if len(ran) > 0 {
			what = fmt.Sprintf("%v", ran)
		}
		return Report{Fail, fmt.Sprintf(
			"the hook chose %s but the plain worker ran as %s: updatedInput was ignored for Agent",
			target, what), nil}
	}
	evidence := make([]string, 0, len(subagents))
	for _, one := range subagents {
		kind := "plain"
		if one.Name != "" {
			kind = "teammate"
		}
		efforts := sorted(unique(one.Efforts))
		shown := "none"
		if len(efforts) > 0 {
			shown = fmt.Sprintf("%v", efforts)
		}
		evidence = append(evidence, fmt.Sprintf("%s %s: recorded effort %s", kind, one.AgentType, shown))
	}
	var efforts []string
	missing := false
	for _, one := range matched {
		efforts = append(efforts, one.Efforts...)
		if len(one.Efforts) == 0 {
			missing = true
		}
	}
	seen := sorted(unique(efforts))
	// A real mismatch wins over an unrelated quota event. Missing evidence
	// during a quota stop, however, is blocked rather than a defect.
	if len(seen) > 0 && !slices.Equal(seen, []string{want}) {
		return Report{Fail, fmt.Sprintf(
			"the worker recorded effort %v instead of %s: the frontmatter effort was not honoured",
			seen, want), evidence}
	}
	if missing {
		return Report{blockedOr(limited, Partial), "not every plain worker has recorded effort; confirm with /tasks", evidence}
	}
	if want == SessionEffort {
		return Report{blockedOr(limited, Partial), "Jev chose the session effort, so the frontmatter effort cannot be told apart; rerun", evidence}
	}
	for _, one := range named {
		if one.AgentType == target && !slices.Equal(sorted(unique(one.Efforts)), []string{want}) {
			evidence = append(evidence, "warning: a teammate (named) spawn dropped the effort "+
				"(anthropics/claude-code#64706); plain spawns are fine")
			break
		}
	}
	if limited {
		return Report{Blocked, "Claude usage limit; worker evidence retained", evidence}
	}
	return Report{Pass, fmt.Sprintf("a plain worker ran as %s at effort %s", target, want), evidence}
}

// analyzeCodexWorker says whether Jev's model and effort reached the Codex
// plugin's companion command.
func analyzeCodexWorker(records []launch.Record, subagents []Subagent, blocked, pluginMissing bool) Report {
	if pluginMissing {
		return Report{Blocked, "the Codex plugin (codex:codex-rescue) is not installed in Claude Code, " +
			"so the codex path cannot be checked here", nil}
	}
	var chosen []launch.Record
	for _, record := range records {
		if record.Kind == "codex-rescue" {
			chosen = append(chosen, record)
		}
	}
	if len(chosen) == 0 {
		return Report{blockedOr(blocked, Partial), "codex-rescue was not launched, so the codex path is unconfirmed", nil}
	}
	last := chosen[len(chosen)-1]
	evidence := []string{fmt.Sprintf("codex-rescue: Jev chose %s / %s", last.Model, last.Effort)}
	read := 0
	for _, one := range subagents {
		if !strings.HasSuffix(one.AgentType, "codex-rescue") {
			continue
		}
		for _, command := range one.Commands {
			if !strings.Contains(command, "codex-companion") {
				continue
			}
			values, ok := CompanionArguments(command)
			if !ok {
				continue
			}
			read++
			if values["model"] == last.Model && values["effort"] == last.Effort {
				return Report{Pass, "the codex flags reached codex-companion", evidence}
			}
		}
	}
	if blocked && read == 0 {
		return Report{Blocked, "Claude stopped before the codex invocation could be verified", evidence}
	}
	return Report{Fail, fmt.Sprintf(
		"codex-companion did not receive --model %s --effort %s: "+
			"the codex-rescue wrapper dropped them or updatedInput was ignored",
		last.Model, last.Effort), evidence}
}

func blockedOr(limited bool, otherwise Status) Status {
	if limited {
		return Blocked
	}
	return otherwise
}

func kinds(subagents []Subagent) []string {
	seen := make([]string, 0, len(subagents))
	for _, one := range subagents {
		seen = append(seen, one.AgentType)
	}
	return unique(seen)
}

func unique(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if !seen[value] {
			seen[value] = true
			out = append(out, value)
		}
	}
	return out
}

func sorted(values []string) []string {
	out := append([]string{}, values...)
	sort.Strings(out)
	return out
}
