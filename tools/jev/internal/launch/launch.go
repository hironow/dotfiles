// Package launch holds the decisions a launch makes: what the user asked for,
// the host's argv, the child's environment, and which worker a delegated call
// runs on. Values in, values out.
package launch

import (
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
)

// Sonnet is the model both hosts run.
const Sonnet = "claude-sonnet-5-5"

// Route is one provider the Pi extension may fall back to during a session.
type Route struct {
	Provider string
	Model    string
}

// Routes lists the providers in the order the extension tries them: other
// subscriptions first, the Claude Code subscription last (so it is left for
// Claude Code itself), then the metered route. Cursor is not a route: Pi hands
// that provider no tools, so a session there cannot launch a worker, run a
// command or edit a file.
func Routes() []Route {
	return []Route{
		{"github-copilot", "claude-sonnet-5.5"},
		{"anthropic", "claude-sonnet-5-5"},
		{"openrouter", "anthropic/claude-sonnet-5.5"},
	}
}

// SessionRules is appended to the host's system prompt. The host picked the
// model and the effort before the session; both stay fixed.
const SessionRules = "The host selected the model and effort before this session. Keep both fixed; " +
	"Pi may switch only to an approved Sonnet 5.5 provider on a usage limit. " +
	"The host owns permissions and approvals. Follow existing repository rules, " +
	"including mandatory independent plan review. Give any required reviewer " +
	"the task, applicable files, limits, and completion criteria; report evidence. " +
	"Complete the requested work, run a relevant check, then report and stop."

// Usage is the message a misused command line gets.
const Usage = `Usage: jev launch {claude|pi} 'task description'
       jev launch {claude|pi} -c|--continue ['prompt']
       jev launch claude -r|--resume [session] ['prompt']
       jev launch pi -r|--resume ['prompt']`

// errUsage and errNoTask carry the message a misused command line is shown.
// Both are printed as written, so they keep their sentence capital and stop.
var (
	//nolint:staticcheck // ST1005: printed to the operator as written.
	errUsage = errors.New(Usage)
	//nolint:staticcheck // ST1005: printed to the operator as written.
	errNoTask = errors.New("Give the task up front so Jev can select an effort profile.")
)

// sessionFlags are the hosts' own flags that pick an earlier session, spelled
// as each host spells them. Only Claude Code's --resume takes a value.
func sessionFlags() []string {
	return []string{"-c", "--continue", "-r", "--resume"}
}

// Launch is what the user asked for: the host, the prompt, and the host's flags
// that pick an earlier session (empty for a new one).
type Launch struct {
	Host   string
	Prompt string
	Resume []string
}

// OnPi says whether the host is Pi: it needs a provider that can serve the
// model, and it is the only host with an extension that takes the key.
func (l Launch) OnPi() bool { return l.Host == "pi" }

// HasTask says whether there is anything for Jev to judge. A session resumed
// without a prompt has nothing.
func (l Launch) HasTask() bool { return l.Prompt != "" }

// ParseArgs reads the launcher's arguments. The error carries the message to show.
func ParseArgs(argv []string) (Launch, error) {
	if len(argv) < 2 || (argv[0] != "claude" && argv[0] != "pi") {
		return Launch{}, errUsage
	}
	host, first, rest := argv[0], argv[1], argv[2:]
	if isSessionFlag(first) || strings.HasPrefix(first, "--resume=") {
		return resumed(host, first, rest)
	}
	task := strings.TrimSpace(strings.Join(argv[1:], " "))
	if task == "" {
		return Launch{}, errNoTask
	}
	return Launch{Host: host, Prompt: task}, nil
}

func isSessionFlag(word string) bool {
	for _, flag := range sessionFlags() {
		if word == flag {
			return true
		}
	}
	return false
}

// resumed reads a resumed session the way the host reads its own flags.
func resumed(host, flag string, words []string) (Launch, error) {
	value, given := "", false
	if after, ok := strings.CutPrefix(flag, "--resume="); ok {
		value, given = after, true
		if host != "claude" || value == "" {
			return Launch{}, errUsage
		}
	}
	if flag == "-c" || flag == "--continue" {
		flag = "--continue"
	} else {
		flag = "--resume"
	}
	takesValue := host == "claude" && flag == "--resume" && !given
	if takesValue && len(words) > 0 && !strings.HasPrefix(words[0], "-") {
		value, words = words[0], words[1:]
	}
	prompt := strings.TrimSpace(strings.Join(words, " "))
	if strings.HasPrefix(prompt, "-") {
		option := strings.Fields(prompt)[0]
		return Launch{}, fmt.Errorf(
			"%s: only -c/--continue and -r/--resume reach the host; run %s directly for other options.\n%s",
			option, host, Usage)
	}
	resume := []string{flag}
	if value != "" {
		resume = append(resume, value)
	}
	return Launch{Host: host, Prompt: prompt, Resume: resume}, nil
}

// Command is the host's argv. A resumed session without a prompt gets no
// positional argument, so the host does not read an empty one.
func Command(host, task, effort, model string, extra, resume []string) []string {
	flag := "--thinking"
	if host == "claude" {
		flag = "--effort"
	}
	command := []string{host, "--model", model, flag, effort, "--append-system-prompt", SessionRules}
	command = append(command, extra...)
	command = append(command, resume...)
	if task != "" {
		command = append(command, task)
	}
	return command
}

// Env is the child's environment. Neither host gets the Jev secret in its own
// environment: the key reaches the Pi extension, and nothing else.
func Env(environ map[string]string, host, key string, extensionReady, codexAgentsReady bool) map[string]string {
	env := keyfile.Without(environ)
	if host != "pi" {
		if _, set := env["RUNOPS_ACTOR_TYPE"]; !set {
			env["RUNOPS_ACTOR_TYPE"] = "ai-agent"
		}
		return env
	}
	env["JEV_ROUTED_SESSION"] = "1"
	if key != "" && extensionReady {
		// The extension consumes this at load and removes it from its own
		// environment, so the bash tool and child sessions never see it.
		// Without our extension in place, the key stays out of Pi.
		env["JEV_KEY_HANDOFF"] = key
	}
	if codexAgentsReady {
		env["JEV_CODEX_AGENTS"] = "1"
	}
	return env
}

// WireWorkers says whether this launch gets the worker agents and the hook.
// A resumed Claude Code session reads no --agents but keeps the --settings
// hook, which would then move every delegated call onto a worker type that
// does not exist. So a resumed session gets neither.
func WireWorkers(l Launch) bool {
	return l.Host == "claude" && len(l.Resume) == 0
}

// ProviderReady reads the extension's readiness probe.
func ProviderReady(code int, output string) bool {
	return code == 0 && strings.TrimSpace(output) == "ready"
}

// ---- Claude Code workers ----

// Claude Code fixes a subagent's effort in its definition; the Agent tool takes
// no effort argument. So each effort gets a definition, and a PreToolUse hook
// moves the launch onto the one Jev picked. Both are injected with --settings
// and --agents, so only a routed session is affected.
const workerPrompt = "You are a worker agent inside a coding session. Complete the delegated task " +
	"fully with the tools available. Report what you changed or found, with " +
	"evidence such as the commands you ran and their results. Do not ask the user " +
	"questions; state assumptions instead."

// Agent is one worker definition, as Claude Code reads it.
type Agent struct {
	Description string `json:"description"`
	Prompt      string `json:"prompt"`
	Model       string `json:"model"`
	Effort      string `json:"effort"`
}

// WorkerAgents are the worker definitions, one per effort.
func WorkerAgents() map[string]Agent {
	agents := make(map[string]Agent, 2)
	for _, effort := range []string{"medium", "high"} {
		agents["worker-"+effort] = Agent{
			Description: "General-purpose worker running at " + effort + " effort",
			Prompt:      workerPrompt,
			Model:       "inherit",
			Effort:      effort,
		}
	}
	return agents
}

// Hook is one hook entry in the session's settings.
type Hook struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Timeout int    `json:"timeout"`
}

// Matcher binds the hooks to the tools they watch.
type Matcher struct {
	Matcher string `json:"matcher"`
	Hooks   []Hook `json:"hooks"`
}

// Settings is the session's settings file, injected with --settings.
type Settings struct {
	Hooks map[string][]Matcher `json:"hooks"`
}

// ClaudeSettings watches the delegating tools and nothing else.
func ClaudeSettings(hookCommand string) Settings {
	return Settings{Hooks: map[string][]Matcher{
		"PreToolUse": {{
			Matcher: "Agent|Task",
			Hooks:   []Hook{{Type: "command", Command: hookCommand, Timeout: 15}},
		}},
	}}
}

// rewritableTypes are the default worker types. A named specialist or an
// explicit model stays as the caller chose it.
func rewritableTypes() []string {
	return []string{"general-purpose", "worker", ""}
}

// PlanAgentRewrite returns the delegated call to run instead, or nil to leave
// the launch alone. The returned input replaces the whole original, so every
// field is copied; the caller's input is never changed.
func PlanAgentRewrite(toolInput map[string]any, effort string) map[string]any {
	if _, ok := toolInput["prompt"].(string); !ok {
		return nil
	}
	if chosen(toolInput["model"]) {
		return nil
	}
	if !contains(rewritableTypes(), named(toolInput["subagent_type"])) {
		return nil
	}
	planned := maps.Clone(toolInput)
	planned["subagent_type"] = "worker-" + effort
	return planned
}

// codexAgentTypes are the agent types that run on Codex.
func codexAgentTypes() []string {
	return []string{"codex:codex-rescue", "codex-rescue"}
}

// explicitCodexFlag says whether a prompt already names a model or an effort.
func explicitCodexFlag(prompt string) bool {
	return regexp.MustCompile(`(^|\s)--(model|effort)([=\s]|$)`).MatchString(prompt)
}

// PlanCodexRewrite hands a Codex worker a model and an effort, or returns nil.
// The plugin's wrapper forwards --model and --effort written in the request, so
// the flags go in front of the prompt. Anything the caller already chose wins.
func PlanCodexRewrite(toolInput map[string]any, model, effort string) map[string]any {
	kind, _ := toolInput["subagent_type"].(string)
	if !contains(codexAgentTypes(), kind) {
		return nil
	}
	prompt, ok := toolInput["prompt"].(string)
	if !ok || explicitCodexFlag(prompt) {
		return nil
	}
	planned := maps.Clone(toolInput)
	planned["prompt"] = fmt.Sprintf("--model %s --effort %s %s", model, effort, prompt)
	return planned
}

// HookEvent is what the hook writes back. There is no permission decision in
// it: moving a call onto a worker must not skip any approval prompt.
type HookEvent struct {
	Output HookOutput `json:"hookSpecificOutput"`
}

// HookOutput replaces the delegated call's whole input.
type HookOutput struct {
	Name         string         `json:"hookEventName"`
	UpdatedInput map[string]any `json:"updatedInput"`
}

// Output wraps a planned rewrite as the hook's answer.
func Output(updatedInput map[string]any) HookEvent {
	return HookEvent{Output: HookOutput{Name: "PreToolUse", UpdatedInput: updatedInput}}
}

// Record is the evidence the live verification reads. It never holds the
// prompt or the key.
type Record struct {
	Kind   string `json:"kind,omitempty"`
	Model  string `json:"model,omitempty"`
	Effort string `json:"effort"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
}

// Decision is what the hook answers, with the evidence to record.
type Decision struct {
	Event  HookEvent
	Record Record
}

// Request is a delegated call that may move onto a worker.
type Request struct {
	ToolInput map[string]any
	// Codex says the call runs on a Codex worker rather than on a Claude one.
	Codex bool
}

// Prompt is what the worker was asked to do.
func (r Request) Prompt() string {
	prompt, _ := r.ToolInput["prompt"].(string)
	return prompt
}

// Delegation reads the hook's payload. A cheap shape check comes first, so
// calls that will not move never reach Jev. The second result says whether this
// one may move.
func Delegation(payload map[string]any) (Request, bool) {
	name, _ := payload["tool_name"].(string)
	if name != "Agent" && name != "Task" {
		return Request{}, false
	}
	toolInput, ok := payload["tool_input"].(map[string]any)
	if !ok {
		return Request{}, false
	}
	if PlanCodexRewrite(toolInput, "", "") != nil {
		return Request{ToolInput: toolInput, Codex: true}, true
	}
	return Request{ToolInput: toolInput}, PlanAgentRewrite(toolInput, "medium") != nil
}

// Decide answers a delegated call that may move.
func (r Request) Decide(model, effort string) Decision {
	if r.Codex {
		return Decision{
			Event:  Output(PlanCodexRewrite(r.ToolInput, model, effort)),
			Record: Record{Kind: "codex-rescue", Model: model, Effort: effort},
		}
	}
	from, _ := r.ToolInput["subagent_type"].(string)
	if from == "" {
		from = "general-purpose"
	}
	return Decision{
		Event:  Output(PlanAgentRewrite(r.ToolInput, effort)),
		Record: Record{Effort: effort, From: from, To: "worker-" + effort},
	}
}

// ---- Codex workers ----

// Sandboxes are the sandboxes a Codex worker may run in.
func Sandboxes() []string {
	return []string{"read-only", "workspace-write"}
}

// Sandbox reads the requested sandbox; read-only unless one is named.
func Sandbox(argv []string) (string, error) {
	if len(argv) == 0 {
		return "read-only", nil
	}
	if len(argv) == 2 && argv[0] == "--sandbox" && contains(Sandboxes(), argv[1]) {
		return argv[1], nil
	}
	return "", fmt.Errorf("usage: jev codex-exec [--sandbox %s]", strings.Join(Sandboxes(), "|"))
}

// ExecCommand runs `codex exec` the way pi-subagents' own adapter runs it, plus
// the model and the effort. A base URL routes the run through a proxy:
// --ignore-user-config leaves only the command line to set it, and this config
// key (not OPENAI_BASE_URL alone) is what moves ChatGPT-login traffic.
func ExecCommand(model, effort, sandbox, finalMessagePath, baseURL string) ([]string, error) {
	if !contains(Sandboxes(), sandbox) {
		return nil, fmt.Errorf("sandbox must be one of %s", strings.Join(Sandboxes(), ", "))
	}
	command := []string{
		"codex", "exec", "--json", "--color", "never",
		"--ephemeral", "--ignore-user-config", "--ignore-rules", "--skip-git-repo-check",
		"-s", sandbox,
		"-m", model,
		"-c", fmt.Sprintf("model_reasoning_effort=%q", effort),
		"-c", `approval_policy="never"`,
	}
	if baseURL != "" {
		command = append(command, "-c", fmt.Sprintf("openai_base_url=%q", baseURL))
	}
	return append(command, "--output-last-message", finalMessagePath, "-"), nil
}

// chosen says whether the caller already picked a model for this call.
func chosen(value any) bool {
	switch typed := value.(type) {
	case nil:
		return false
	case string:
		return typed != ""
	case bool:
		return typed
	case float64:
		return typed != 0
	}
	return true
}

// named reads a subagent type. Anything that is not a string is not one of
// ours, so it is returned as text that matches no default type.
func named(value any) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		return typed
	}
	return fmt.Sprint(value)
}

func contains(known []string, value string) bool {
	for _, one := range known {
		if one == value {
			return true
		}
	}
	return false
}

// ReadRecords reads the hook's own log: one record a line. A line that is not
// a record is skipped, so a half-written last line costs nothing.
func ReadRecords(lines []string) []Record {
	records := make([]Record, 0, len(lines))
	for _, line := range lines {
		var record Record
		if err := json.Unmarshal([]byte(line), &record); err != nil {
			continue
		}
		records = append(records, record)
	}
	return records
}
