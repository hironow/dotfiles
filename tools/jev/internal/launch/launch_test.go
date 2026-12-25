package launch_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
)

func TestALaunchSaysWhichHostItIsOnAndWhetherThereIsATask(t *testing.T) {
	for _, c := range []struct {
		launch        launch.Launch
		onPi, hasTask bool
	}{
		{launch.Launch{Host: "pi", Prompt: "fix"}, true, true},
		{launch.Launch{Host: "pi", Resume: []string{"-c"}}, true, false},
		{launch.Launch{Host: "claude", Prompt: "fix"}, false, true},
		{launch.Launch{Host: "claude", Resume: []string{"-c"}}, false, false},
	} {
		if got := c.launch.OnPi(); got != c.onPi {
			t.Errorf("%+v: OnPi = %v", c.launch, got)
		}
		if got := c.launch.HasTask(); got != c.hasTask {
			t.Errorf("%+v: HasTask = %v", c.launch, got)
		}
	}
}

func TestParseArgsJoinsTheTaskAndRejectsBadUsage(t *testing.T) {
	got, err := launch.ParseArgs([]string{"claude", "fix", "the", "bug"})
	if err != nil {
		t.Fatalf("ParseArgs: %v", err)
	}
	if got.Host != "claude" || got.Prompt != "fix the bug" || len(got.Resume) != 0 {
		t.Errorf("ParseArgs = %+v, want a fresh claude launch with the joined task", got)
	}
	for _, argv := range [][]string{{"claude"}, {"gemini", "task"}, {"pi", "  "}, {}} {
		if _, err := launch.ParseArgs(argv); err == nil {
			t.Errorf("ParseArgs(%v) was accepted", argv)
		}
	}
}

func TestResumeFlagsFollowEachHost(t *testing.T) {
	for name, c := range map[string]struct {
		argv []string
		want launch.Launch
	}{
		// Claude Code: -c/--continue takes no value; -r/--resume takes an
		// optional session id or search term, then the prompt follows.
		"claude -c":            {[]string{"claude", "-c"}, launch.Launch{Host: "claude", Resume: []string{"--continue"}}},
		"claude --continue":    {[]string{"claude", "--continue", "next", "step"}, launch.Launch{Host: "claude", Prompt: "next step", Resume: []string{"--continue"}}},
		"claude -r":            {[]string{"claude", "-r"}, launch.Launch{Host: "claude", Resume: []string{"--resume"}}},
		"claude -r with an id": {[]string{"claude", "-r", "abc"}, launch.Launch{Host: "claude", Resume: []string{"--resume", "abc"}}},
		"claude -r id prompt":  {[]string{"claude", "--resume", "abc", "do", "more"}, launch.Launch{Host: "claude", Prompt: "do more", Resume: []string{"--resume", "abc"}}},
		"claude --resume=id":   {[]string{"claude", "--resume=abc", "do more"}, launch.Launch{Host: "claude", Prompt: "do more", Resume: []string{"--resume", "abc"}}},
		// Pi: both flags take no value, so what follows is the prompt.
		"pi -c":       {[]string{"pi", "-c"}, launch.Launch{Host: "pi", Resume: []string{"--continue"}}},
		"pi -r":       {[]string{"pi", "-r"}, launch.Launch{Host: "pi", Resume: []string{"--resume"}}},
		"pi --resume": {[]string{"pi", "--resume", "next", "step"}, launch.Launch{Host: "pi", Prompt: "next step", Resume: []string{"--resume"}}},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := launch.ParseArgs(c.argv)
			if err != nil {
				t.Fatalf("ParseArgs: %v", err)
			}
			if got.Host != c.want.Host || got.Prompt != c.want.Prompt || !slices.Equal(got.Resume, c.want.Resume) {
				t.Errorf("ParseArgs = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestResumeRejectsWhatTheHostWouldReadDifferently(t *testing.T) {
	for name, argv := range map[string][]string{
		"Pi's --resume takes no value":   {"pi", "--resume=abc"},
		"an empty session id":            {"claude", "--resume="},
		"another host option":            {"claude", "-c", "--fork-session"},
		"an option after the session id": {"claude", "-r", "abc", "-x"},
		"two session flags":              {"pi", "-c", "-r"},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := launch.ParseArgs(argv); err == nil {
				t.Errorf("ParseArgs(%v) was accepted", argv)
			}
		})
	}
}

func TestCommandPinsModelEffortAndRules(t *testing.T) {
	want := []string{
		"claude", "--model", launch.Sonnet, "--effort", "high",
		"--append-system-prompt", launch.SessionRules, "task",
	}
	if got := launch.Command("claude", "task", "high", launch.Sonnet, nil, nil); !slices.Equal(got, want) {
		t.Errorf("Command = %v, want %v", got, want)
	}
	pi := launch.Command("pi", "task", "medium", "cursor/x", nil, nil)
	if !slices.Equal(pi[:5], []string{"pi", "--model", "cursor/x", "--thinking", "medium"}) {
		t.Errorf("the Pi command = %v", pi)
	}
}

func TestCommandPutsExtraAndResumeBeforeThePrompt(t *testing.T) {
	got := launch.Command("claude", "do more", "high", launch.Sonnet,
		[]string{"--x", "1"}, []string{"--resume", "abc"})
	if tail := got[len(got)-5:]; !slices.Equal(tail, []string{"--x", "1", "--resume", "abc", "do more"}) {
		t.Errorf("the command ends with %v", tail)
	}
	// Resumed without a prompt: no empty positional for the host to read.
	resumed := launch.Command("pi", "", "medium", "cursor/x", nil, []string{"--continue"})
	if resumed[len(resumed)-1] != "--continue" {
		t.Errorf("the command ends with %q", resumed[len(resumed)-1])
	}
}

func TestEnvNeverLeaksTheKeyAndLeavesTheInputAlone(t *testing.T) {
	environ := map[string]string{"TYPESAFE_API_KEY": "s", "TYPESAFE_AI_API_KEY": "s", "PATH": "/bin"}
	env := launch.Env(environ, "claude", "s", true, false)
	for _, name := range []string{"TYPESAFE_API_KEY", "TYPESAFE_AI_API_KEY", "JEV_KEY_HANDOFF"} {
		if _, set := env[name]; set {
			t.Errorf("%s reached the child", name)
		}
	}
	if env["PATH"] != "/bin" || env["RUNOPS_ACTOR_TYPE"] != "ai-agent" {
		t.Errorf("env = %v", env)
	}
	if environ["TYPESAFE_API_KEY"] != "s" {
		t.Error("the caller's environment was changed")
	}
}

func TestEnvKeepsAnExistingActorType(t *testing.T) {
	env := launch.Env(map[string]string{"RUNOPS_ACTOR_TYPE": "human"}, "claude", "", false, false)
	if env["RUNOPS_ACTOR_TYPE"] != "human" {
		t.Errorf("RUNOPS_ACTOR_TYPE = %q, want human", env["RUNOPS_ACTOR_TYPE"])
	}
}

func TestPiGetsTheKeyOnlyForAnInstalledExtension(t *testing.T) {
	for name, c := range map[string]struct {
		key      string
		ready    bool
		handedOn bool
	}{
		"a key and our extension":  {"s", true, true},
		"a key but no extension":   {"s", false, false},
		"our extension but no key": {"", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			env := launch.Env(nil, "pi", c.key, c.ready, false)
			if env["JEV_ROUTED_SESSION"] != "1" {
				t.Error("the Pi session was not marked as routed")
			}
			if _, set := env["JEV_KEY_HANDOFF"]; set != c.handedOn {
				t.Errorf("the key was handed on: %v, want %v", set, c.handedOn)
			}
			if _, set := env["TYPESAFE_API_KEY"]; set {
				t.Error("the key reached the child's environment")
			}
		})
	}
}

func TestPiLearnsWhetherTheCodexAgentsAreInstalled(t *testing.T) {
	for name, c := range map[string]struct {
		host  string
		ready bool
		flag  bool
	}{
		"Pi with the agents":    {"pi", true, true},
		"Pi without the agents": {"pi", false, false},
		"Claude Code":           {"claude", true, false},
	} {
		t.Run(name, func(t *testing.T) {
			env := launch.Env(nil, c.host, "", true, c.ready)
			if (env["JEV_CODEX_AGENTS"] == "1") != c.flag {
				t.Errorf("JEV_CODEX_AGENTS = %q, want the flag to be %v", env["JEV_CODEX_AGENTS"], c.flag)
			}
		})
	}
}

func TestWireWorkersOnlyForAFreshClaudeSession(t *testing.T) {
	for name, c := range map[string]struct {
		argv []string
		want bool
	}{
		"a fresh claude session": {[]string{"claude", "run"}, true},
		"a resumed one":          {[]string{"claude", "-c"}, false},
		"pi":                     {[]string{"pi", "run"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			parsed, err := launch.ParseArgs(c.argv)
			if err != nil {
				t.Fatalf("ParseArgs: %v", err)
			}
			if got := launch.WireWorkers(parsed); got != c.want {
				t.Errorf("WireWorkers = %v, want %v", got, c.want)
			}
		})
	}
}

func TestProviderReadyRequiresBothSignals(t *testing.T) {
	if !launch.ProviderReady(0, "ready\n") {
		t.Error("a ready provider was read as unready")
	}
	if launch.ProviderReady(1, "ready") || launch.ProviderReady(0, "unready") {
		t.Error("an unready provider was read as ready")
	}
}

func TestWorkerAgentsDifferOnlyByEffort(t *testing.T) {
	agents := launch.WorkerAgents()
	if len(agents) != 2 {
		t.Fatalf("there are %d workers, want 2", len(agents))
	}
	prompts := map[string]bool{}
	for name, agent := range agents {
		if agent.Effort != strings.TrimPrefix(name, "worker-") {
			t.Errorf("%s runs at %q", name, agent.Effort)
		}
		if agent.Model != "inherit" {
			t.Errorf("%s pins the model to %q", name, agent.Model)
		}
		prompts[agent.Prompt] = true
	}
	if len(prompts) != 1 {
		t.Error("the workers differ by more than their effort")
	}
}

func TestClaudeSettingsWatchTheDelegatingToolsOnly(t *testing.T) {
	settings := launch.ClaudeSettings("jev hook agent")
	matchers := settings.Hooks["PreToolUse"]
	if len(matchers) != 1 || matchers[0].Matcher != "Agent|Task" {
		t.Fatalf("the hook watches %+v", matchers)
	}
	hook := matchers[0].Hooks[0]
	if hook.Command != "jev hook agent" || hook.Timeout != 15 || hook.Type != "command" {
		t.Errorf("the hook = %+v", hook)
	}
	if len(settings.Hooks) != 1 {
		t.Errorf("the session settings carry more than the one hook: %v", settings.Hooks)
	}
}

func TestDefaultWorkerTypesMoveOntoTheChosenEffort(t *testing.T) {
	for _, kind := range []any{"general-purpose", "worker", nil, ""} {
		toolInput := map[string]any{"prompt": "p", "description": "d"}
		if kind != nil {
			toolInput["subagent_type"] = kind
		}
		planned := launch.PlanAgentRewrite(toolInput, "high")
		if planned == nil {
			t.Fatalf("a %v worker was left alone", kind)
		}
		if planned["subagent_type"] != "worker-high" || planned["prompt"] != "p" || planned["description"] != "d" {
			t.Errorf("planned = %v", planned)
		}
		if kind != nil && toolInput["subagent_type"] != kind {
			t.Error("the caller's input was changed")
		}
	}
}

func TestAModelThatPicksNothingIsNoChoice(t *testing.T) {
	for name, model := range map[string]any{
		"an empty name": "",
		"a zero number": float64(0),
		"false":         false,
		"no model":      nil,
	} {
		t.Run(name, func(t *testing.T) {
			toolInput := map[string]any{"prompt": "p", "subagent_type": "worker", "model": model}
			planned := launch.PlanAgentRewrite(toolInput, "high")
			if planned == nil {
				t.Fatal("the worker was left alone")
			}
			if planned["subagent_type"] != "worker-high" {
				t.Errorf("planned = %v", planned)
			}
		})
	}
}

func TestOtherLaunchesAreLeftToTheirOwner(t *testing.T) {
	for name, toolInput := range map[string]map[string]any{
		"a named specialist":               {"prompt": "p", "subagent_type": "Explore"},
		"someone's own agent":              {"prompt": "p", "subagent_type": "my-reviewer"},
		"an explicit model":                {"prompt": "p", "subagent_type": "general-purpose", "model": "haiku"},
		"a model given as a number":        {"prompt": "p", "subagent_type": "general-purpose", "model": float64(1)},
		"a model given as true":            {"prompt": "p", "subagent_type": "general-purpose", "model": true},
		"no prompt":                        {"subagent_type": "general-purpose"},
		"a prompt that is not text":        {"prompt": 3, "subagent_type": "general-purpose"},
		"a subagent type that is not text": {"prompt": "p", "subagent_type": 3},
	} {
		t.Run(name, func(t *testing.T) {
			if planned := launch.PlanAgentRewrite(toolInput, "high"); planned != nil {
				t.Errorf("the call was moved: %v", planned)
			}
		})
	}
}

func TestOutputReplacesTheInputWithoutDecidingPermission(t *testing.T) {
	event := launch.Output(map[string]any{"prompt": "p", "subagent_type": "worker-high"})
	if event.Output.Name != "PreToolUse" {
		t.Errorf("the hook answered for %q", event.Output.Name)
	}
	if event.Output.UpdatedInput["subagent_type"] != "worker-high" {
		t.Errorf("the updated input = %v", event.Output.UpdatedInput)
	}
}

func TestDelegationPrecedesTheEffortRequest(t *testing.T) {
	for name, payload := range map[string]map[string]any{
		"nothing at all":                 nil,
		"no input":                       {"tool_name": "Task"},
		"another tool":                   {"tool_name": "Other", "tool_input": map[string]any{"prompt": "x"}},
		"an input that is not an object": {"tool_name": "Agent", "tool_input": "x"},
	} {
		t.Run(name, func(t *testing.T) {
			if request, found := launch.Delegation(payload); found {
				t.Errorf("the call reached Jev: %+v", request)
			}
		})
	}
	for kind, codex := range map[string]bool{"codex-rescue": true, "worker": false} {
		request, found := launch.Delegation(map[string]any{
			"tool_name":  "Agent",
			"tool_input": map[string]any{"prompt": "x", "subagent_type": kind},
		})
		if !found || request.Codex != codex || request.Prompt() != "x" {
			t.Fatalf("%s: request = %+v", kind, request)
		}
		model := ""
		if codex {
			model = "model"
		}
		decision := request.Decide(model, "high")
		want := launch.Record{Effort: "high", From: "worker", To: "worker-high"}
		if codex {
			want = launch.Record{Kind: "codex-rescue", Model: "model", Effort: "high"}
		}
		if decision.Record != want {
			t.Errorf("%s: record = %+v, want %+v", kind, decision.Record, want)
		}
		moved := map[string]any{"prompt": "x", "subagent_type": "worker-high"}
		if codex {
			moved = map[string]any{"prompt": "--model model --effort high x", "subagent_type": kind}
		}
		if got := decision.Event.Output.UpdatedInput; !maps.Equal(got, moved) {
			t.Errorf("%s: the call became %v, want %v", kind, got, moved)
		}
	}
}

func TestADefaultWorkerWithoutATypeIsRecordedAsGeneralPurpose(t *testing.T) {
	request, found := launch.Delegation(map[string]any{
		"tool_name":  "Agent",
		"tool_input": map[string]any{"prompt": "x"},
	})
	if !found {
		t.Fatal("the call did not reach Jev")
	}
	decision := request.Decide("", "medium")
	if decision.Record.From != "general-purpose" {
		t.Errorf("record = %+v", decision)
	}
}

func TestCodexRescueGetsFlagsBeforeItsPrompt(t *testing.T) {
	for _, agent := range []string{"codex:codex-rescue", "codex-rescue"} {
		toolInput := map[string]any{"prompt": "fix the flaky test", "subagent_type": agent, "description": "d"}
		planned := launch.PlanCodexRewrite(toolInput, "gpt-6.1-sol", "medium")
		if planned == nil {
			t.Fatalf("%s was left alone", agent)
		}
		if planned["prompt"] != "--model gpt-6.1-sol --effort medium fix the flaky test" {
			t.Errorf("prompt = %q", planned["prompt"])
		}
		if planned["description"] != "d" || planned["subagent_type"] != agent {
			t.Errorf("the other fields were lost: %v", planned)
		}
		if toolInput["prompt"] != "fix the flaky test" {
			t.Error("the caller's input was changed")
		}
	}
}

func TestAnExplicitChoiceOrAnotherAgentIsLeftAlone(t *testing.T) {
	for name, toolInput := range map[string]map[string]any{
		"an explicit model":      {"prompt": "--model gpt-6-luna fix it", "subagent_type": "codex:codex-rescue"},
		"an explicit effort":     {"prompt": "fix it --effort high", "subagent_type": "codex:codex-rescue"},
		"a model written with =": {"prompt": "--model=gpt-6-luna fix it", "subagent_type": "codex:codex-rescue"},
		"a Claude worker":        {"prompt": "fix it", "subagent_type": "general-purpose"},
		"another plugin agent":   {"prompt": "fix it", "subagent_type": "codex:other"},
		"no prompt":              {"subagent_type": "codex:codex-rescue"},
	} {
		t.Run(name, func(t *testing.T) {
			if planned := launch.PlanCodexRewrite(toolInput, "gpt-6.1-sol", "medium"); planned != nil {
				t.Errorf("the call was changed: %v", planned)
			}
		})
	}
}

func TestSandboxFlagIsExact(t *testing.T) {
	if got, err := launch.Sandbox(nil); err != nil || got != "read-only" {
		t.Errorf("Sandbox() = (%q, %v)", got, err)
	}
	if got, err := launch.Sandbox([]string{"--sandbox", "workspace-write"}); err != nil || got != "workspace-write" {
		t.Errorf("Sandbox(--sandbox workspace-write) = (%q, %v)", got, err)
	}
	for _, argv := range [][]string{{"--other", "read-only"}, {"--sandbox"}, {"--sandbox", "unknown"}, {"--sandbox", "danger-full-access"}} {
		if _, err := launch.Sandbox(argv); err == nil {
			t.Errorf("Sandbox(%v) was accepted", argv)
		}
	}
}

func TestExecCommandOwnsTheSandboxAndPinsModelAndEffort(t *testing.T) {
	command, err := launch.ExecCommand("gpt-6.1-sol", "high", "workspace-write", "/tmp/out.txt", "")
	if err != nil {
		t.Fatalf("ExecCommand: %v", err)
	}
	if !slices.Equal(command[:2], []string{"codex", "exec"}) {
		t.Errorf("the command starts with %v", command[:2])
	}
	for flag, want := range map[string]string{"-s": "workspace-write", "-m": "gpt-6.1-sol", "--output-last-message": "/tmp/out.txt"} {
		at := slices.Index(command, flag)
		if at < 0 || command[at+1] != want {
			t.Errorf("%s is not followed by %q: %v", flag, want, command)
		}
	}
	for _, want := range []string{`model_reasoning_effort="high"`, `approval_policy="never"`, "--ignore-user-config"} {
		if !slices.Contains(command, want) {
			t.Errorf("the command is missing %q", want)
		}
	}
	if command[len(command)-1] != "-" {
		t.Error("the prompt is not read from standard input")
	}
}

func TestExecCommandRoutesThroughAProxyOnlyWhenGivenOne(t *testing.T) {
	plain, err := launch.ExecCommand("gpt-6.1-sol", "high", "read-only", "/tmp/o", "")
	if err != nil {
		t.Fatalf("ExecCommand: %v", err)
	}
	for _, part := range plain {
		if strings.Contains(part, "openai_base_url") {
			t.Errorf("an unrouted run carries %q", part)
		}
	}
	routed, err := launch.ExecCommand("gpt-6.1-sol", "high", "read-only", "/tmp/o", "http://127.0.0.1:1/v1")
	if err != nil {
		t.Fatalf("ExecCommand: %v", err)
	}
	at := slices.Index(routed, `openai_base_url="http://127.0.0.1:1/v1"`)
	if at < 1 || routed[at-1] != "-c" {
		t.Errorf("the route is not passed as a config key: %v", routed)
	}
	if routed[len(routed)-1] != "-" {
		t.Error("the prompt is not read from standard input")
	}
}

func TestExecCommandRefusesAnUnknownSandbox(t *testing.T) {
	if _, err := launch.ExecCommand("gpt-6.1-sol", "high", "danger-full-access", "/tmp/x", ""); err == nil {
		t.Error("an unknown sandbox was accepted")
	}
}

func TestReadRecordsSkipsALineThatIsNotARecord(t *testing.T) {
	lines := []string{
		`{"effort":"high","from":"a","to":"b"}`,
		"half a line",
		`{"kind":"codex-exec","model":"gpt-6","effort":"medium"}`,
	}
	records := launch.ReadRecords(lines)
	if len(records) != 2 {
		t.Fatalf("records = %+v, want 2", records)
	}
	if records[0].To != "b" || records[0].Effort != "high" || records[0].Kind != "" {
		t.Fatalf("first record = %+v", records[0])
	}
	if records[1].Kind != "codex-exec" || records[1].Model != "gpt-6" {
		t.Fatalf("second record = %+v", records[1])
	}
}
