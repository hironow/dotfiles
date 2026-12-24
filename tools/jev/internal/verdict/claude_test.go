package verdict_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
	"github.com/hironow/dotfiles/tools/jev/internal/verdict"
)

var (
	record      = launch.Record{Effort: "high", From: "general-purpose", To: "worker-high"}
	codexRecord = launch.Record{Kind: "codex-rescue", Model: "gpt-6-astra", Effort: "low"}
	ok          = verdict.Subagent{AgentType: "worker-high", Efforts: []string{"high", "high"}}
)

const companion = `node "/p/codex-companion.mjs" task --write --model gpt-6-astra --effort low "fix it"`

func codexOK(commands ...string) verdict.Subagent {
	if len(commands) == 0 {
		commands = []string{companion}
	}
	return verdict.Subagent{AgentType: "codex:codex-rescue", Efforts: []string{"medium"}, Commands: commands}
}

func limitStream() []string {
	return []string{`{"type":"result","is_error":true,"result":"You've hit your weekly limit · resets Oct 4"}`}
}

func TestPassNeedsTheRewrittenTypeAndTheChosenEffort(t *testing.T) {
	report := verdict.AnalyzeClaude(nil, []launch.Record{record}, []verdict.Subagent{ok}, "", false)
	if report.Status != verdict.Pass {
		t.Errorf("report = %+v", report)
	}
}

func TestTheWeeklyLimitIsBlockedNotFailed(t *testing.T) {
	report := verdict.AnalyzeClaude(limitStream(), nil, nil, "", false)
	if report.Status != verdict.Blocked {
		t.Errorf("report = %+v", report)
	}
}

func TestALoggedOutCLIIsBlockedNotFailed(t *testing.T) {
	for _, result := range []string{"Not logged in", "Failed to authenticate: OAuth session expired"} {
		stream := []string{`{"type":"result","is_error":true,"result":"` + result + `"}`}
		if got := verdict.AnalyzeClaude(stream, nil, nil, "", false); got.Status != verdict.Blocked {
			t.Errorf("%q: report = %+v", result, got)
		}
	}
}

func TestOnlyStructuredProviderLimitEventsBlockTheVerification(t *testing.T) {
	for _, event := range []string{
		`{"type":"assistant","error":"rate_limit","isApiErrorMessage":true}`,
		`{"type":"assistant","error":"rate_limit"}`,
		`{"type":"result","is_error":true,"result":"You've hit your weekly limit"}`,
	} {
		if got := verdict.AnalyzeClaude([]string{event}, nil, nil, "", false); got.Status != verdict.Blocked {
			t.Errorf("%s: report = %+v", event, got)
		}
	}
}

func TestQuotedOrMalformedLimitTextCannotHideRealWorkerResults(t *testing.T) {
	for _, event := range []string{
		`{"type":"assistant","message":{"content":[{"type":"text","text":"You've hit your weekly limit"}]}}`,
		`{"type":"user","content":"You've hit your weekly limit"}`,
		`{"type":"tool_result","content":"You've hit your weekly limit"}`,
		`{"type":"result","is_error":false,"result":"You've hit your weekly limit"}`,
		`{"type":"result","is_error":"true","result":"You've hit your weekly limit"}`,
		`{"type":"result","is_error":true,"result":"Fixture says \"You've hit your weekly limit\""}`,
		`{"type":"assistant","error":"authentication_failed","isApiErrorMessage":true}`,
		`{"type":"assistant","error":"rate_limit","isApiErrorMessage":false}`,
		`{"type":"assistant","error":"rate_limit","isApiErrorMessage":"true"}`,
		`["You've hit your weekly limit"]`,
		`"You've hit your weekly limit"`,
		`null`,
	} {
		lines := []string{event, "not JSON: You've hit your weekly limit"}
		if got := verdict.AnalyzeClaude(lines, []launch.Record{record}, []verdict.Subagent{ok}, "", false); got.Status != verdict.Pass {
			t.Errorf("%s: a good run read as %+v", event, got)
		}
		wrong := verdict.Subagent{AgentType: "worker-high", Efforts: []string{"medium"}}
		if got := verdict.AnalyzeClaude(lines, []launch.Record{record}, []verdict.Subagent{wrong}, "", false); got.Status != verdict.Fail {
			t.Errorf("%s: a defect read as %+v", event, got)
		}
	}
}

func TestAProvenDefectIsNotHiddenByARealUsageLimit(t *testing.T) {
	for name, c := range map[string]struct {
		subagent verdict.Subagent
		debug    string
	}{
		"the hook output was rejected": {ok, "[DEBUG] Hook output ... unrecognized key(s) in object: updatedInput"},
		"the default type was kept":    {verdict.Subagent{AgentType: "general-purpose", Efforts: []string{"high"}}, ""},
		"the effort was dropped":       {verdict.Subagent{AgentType: "worker-high", Efforts: []string{"medium"}}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := verdict.AnalyzeClaude(limitStream(), []launch.Record{record}, []verdict.Subagent{c.subagent}, c.debug, false)
			if got.Status != verdict.Fail {
				t.Errorf("report = %+v", got)
			}
		})
	}
}

func TestALimitKeepsEvidenceAndBlocksWhereNothingWasProven(t *testing.T) {
	// Nothing ran at all: blocked, not a defect.
	if got := verdict.AnalyzeClaude(limitStream(), []launch.Record{record}, nil, "", false); got.Status != verdict.Blocked {
		t.Errorf("no worker at all = %+v", got)
	}
	// The worker ran and was right: the limit does not discard that.
	if got := verdict.AnalyzeClaude(limitStream(), []launch.Record{record}, []verdict.Subagent{ok}, "", false); got.Status != verdict.Blocked {
		t.Errorf("a proven worker = %+v", got)
	}
	// It ran but recorded no effort: blocked rather than partial.
	none := verdict.Subagent{AgentType: "worker-high"}
	if got := verdict.AnalyzeClaude(limitStream(), []launch.Record{record}, []verdict.Subagent{none}, "", false); got.Status != verdict.Blocked {
		t.Errorf("a worker without evidence = %+v", got)
	}
}

func TestTheDebugLogIsReadOnlyForTheSchemaDiagnostic(t *testing.T) {
	for name, c := range map[string]struct {
		debug string
		want  verdict.Status
	}{
		"the captured diagnostic": {"[DEBUG] Hook JSON output had unrecognized keys (ignored): updatedInput.", verdict.Fail},
		"a plain rejection":       {"[DEBUG] Hook output ... unrecognized key(s) in object: updatedInput", verdict.Fail},
		"an unrelated warning": {`[DEBUG] Hooks: Parsed initial response: {"hookSpecificOutput":` +
			`{"hookEventName":"PreToolUse","updatedInput":{"subagent_type":"worker-high"}}}` + "\n" +
			"[DEBUG] Successfully parsed and validated hook JSON output\n" +
			"[DEBUG] Hook JSON output had unrecognized keys (ignored): metrics.", verdict.Pass},
		"words inside a valid payload": {`[DEBUG] Hooks: Parsed initial response: {"updatedInput":` +
			`{"prompt":"Fix an unrecognized key(s) in object: updatedInput error"}}`, verdict.Pass},
	} {
		t.Run(name, func(t *testing.T) {
			got := verdict.AnalyzeClaude(nil, []launch.Record{record}, []verdict.Subagent{ok}, c.debug, false)
			if got.Status != c.want {
				t.Errorf("report = %+v, want %s", got, c.want)
			}
			if c.want == verdict.Fail && !strings.Contains(got.Reason, "schema") {
				t.Errorf("the reason does not name the schema: %q", got.Reason)
			}
		})
	}
}

func TestWhatTheWorkerRecordsDecidesTheVerdict(t *testing.T) {
	for name, c := range map[string]struct {
		records   []launch.Record
		subagents []verdict.Subagent
		want      verdict.Status
		reason    string
	}{
		"no hook record at all": {nil, []verdict.Subagent{ok}, verdict.Fail, "the hook never recorded"},
		"the default type was kept": {
			[]launch.Record{record},
			[]verdict.Subagent{{AgentType: "general-purpose", Efforts: []string{"medium"}}},
			verdict.Fail, "updatedInput",
		},
		"the session effort was recorded": {
			[]launch.Record{record},
			[]verdict.Subagent{{AgentType: "worker-high", Efforts: []string{"medium"}}},
			verdict.Fail, "frontmatter",
		},
		"no recorded effort": {
			[]launch.Record{record},
			[]verdict.Subagent{{AgentType: "worker-high"}},
			verdict.Partial, "/tasks",
		},
		"Jev chose the session effort": {
			[]launch.Record{{Effort: "medium", From: "general-purpose", To: "worker-medium"}},
			[]verdict.Subagent{{AgentType: "worker-medium", Efforts: []string{"medium"}}},
			verdict.Partial, "cannot be told apart",
		},
		"no subagent at all": {[]launch.Record{record}, nil, verdict.Fail, "nothing"},
	} {
		t.Run(name, func(t *testing.T) {
			got := verdict.AnalyzeClaude(nil, c.records, c.subagents, "", false)
			if got.Status != c.want || !strings.Contains(got.Reason, c.reason) {
				t.Errorf("report = %+v, want %s mentioning %q", got, c.want, c.reason)
			}
		})
	}
}

func TestANamedTeammateDroppingTheEffortIsOnlyAWarning(t *testing.T) {
	teammate := verdict.Subagent{AgentType: "worker-high", Name: "probe", Efforts: []string{"medium"}}
	got := verdict.AnalyzeClaude(nil, []launch.Record{record}, []verdict.Subagent{ok, teammate}, "", false)
	if got.Status != verdict.Pass {
		t.Fatalf("report = %+v", got)
	}
	found := false
	for _, line := range got.Evidence {
		if strings.Contains(line, "teammate") && strings.Contains(line, "warning") {
			found = true
		}
	}
	if !found {
		t.Errorf("the warning is missing from %v", got.Evidence)
	}
}

func TestPassAlsoNeedsTheCodexFlagsToReachTheCompanion(t *testing.T) {
	got := verdict.AnalyzeClaude(nil, []launch.Record{record, codexRecord},
		[]verdict.Subagent{ok, codexOK()}, "", true)
	if got.Status != verdict.Pass {
		t.Fatalf("report = %+v", got)
	}
	found := false
	for _, line := range got.Evidence {
		if strings.Contains(line, "codex") {
			found = true
		}
	}
	if !found {
		t.Errorf("the codex evidence is missing from %v", got.Evidence)
	}
}

func TestCodexEvidenceRequiresExactArguments(t *testing.T) {
	for name, command := range map[string]string{
		"another model and effort":       `node "/p/codex-companion.mjs" task --write --model gpt-6-astra-other --effort lower "fix it"`,
		"the flags inside the task text": `node "/p/codex-companion.mjs" task "say --model gpt-6-astra --effort low"`,
		"a short option written with =":  `node "/p/codex-companion.mjs" task --write -m=gpt-6-astra --effort low "fix it"`,
		"the flags behind a comment":     `node "/p/codex-companion.mjs" task # --model gpt-6-astra --effort low`,
		"the model name given to --cwd":  `node "/p/codex-companion.mjs" task --write --cwd "--model" --effort low "fix it"`,
		"the whole line quoted":          `echo 'node /p/codex-companion.mjs task --model gpt-6-astra --effort low'`,
		"a compound command":             `echo OK; node "/p/codex-companion.mjs" task --model gpt-6-astra --effort low "fix it"`,
		"the flag twice":                 `node "/p/codex-companion.mjs" task --model gpt-6-astra --model gpt-6-luna --effort low "fix it"`,
		"the flags after --":             `node "/p/codex-companion.mjs" task --write -- "--model gpt-6-astra --effort low"`,
		"a different model":              strings.ReplaceAll(companion, "gpt-6-astra", "gpt-6-luna"),
		"no flags at all":                `node "/p/codex-companion.mjs" task "fix it"`,
	} {
		t.Run(name, func(t *testing.T) {
			got := verdict.AnalyzeClaude(nil, []launch.Record{record, codexRecord},
				[]verdict.Subagent{ok, codexOK(command)}, "", true)
			if got.Status == verdict.Pass {
				t.Errorf("%q proved the invocation", command)
			}
		})
	}
}

func TestADirectCompanionInvocationWithExactFlagsPasses(t *testing.T) {
	for _, command := range []string{
		companion,
		strings.ReplaceAll(companion, "--model gpt-6-astra --effort low", "--model=gpt-6-astra --effort=low"),
		strings.ReplaceAll(companion, "--model gpt-6-astra", "-m gpt-6-astra"),
	} {
		got := verdict.AnalyzeClaude(nil, []launch.Record{record, codexRecord},
			[]verdict.Subagent{ok, codexOK(command)}, "", true)
		if got.Status != verdict.Pass {
			t.Errorf("%q: report = %+v", command, got)
		}
	}
}

func TestNoCodexLaunchIsUnconfirmedNotAPass(t *testing.T) {
	got := verdict.AnalyzeClaude(nil, []launch.Record{record}, []verdict.Subagent{ok}, "", true)
	if got.Status != verdict.Partial || !strings.Contains(got.Reason, "codex") {
		t.Errorf("report = %+v", got)
	}
}

func TestAMissingCodexPluginIsBlockedNotAFailure(t *testing.T) {
	stream := []string{
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"call-3","name":"Agent",` +
			`"input":{"subagent_type":"codex:codex-rescue","prompt":"p"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"call-3","is_error":true,` +
			`"content":"Agent type 'codex:codex-rescue' not found"}]}}`,
	}
	got := verdict.AnalyzeClaude(stream, []launch.Record{record}, []verdict.Subagent{ok}, "", true)
	if got.Status != verdict.Blocked || !strings.Contains(got.Reason, "not installed") {
		t.Errorf("report = %+v", got)
	}
	// The same error from another call does not excuse the codex path.
	other := []string{
		`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"call-1","name":"Agent",` +
			`"input":{"subagent_type":"general-purpose","prompt":"p"}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"call-1","is_error":true,` +
			`"content":"Agent type 'whatever' not found"}]}}`,
	}
	if got := verdict.AnalyzeClaude(other, []launch.Record{record}, []verdict.Subagent{ok}, "", true); got.Status == verdict.Blocked {
		t.Errorf("an unrelated error blocked the check: %+v", got)
	}
}

func TestTheWorseOfTheWorkerAndCodexVerdictsWins(t *testing.T) {
	dropped := codexOK(`node "/p/codex-companion.mjs" task "fix it"`)
	got := verdict.AnalyzeClaude(nil, []launch.Record{record, codexRecord},
		[]verdict.Subagent{ok, dropped}, "", true)
	if got.Status != verdict.Fail || !strings.Contains(got.Reason, "codex-companion") {
		t.Errorf("report = %+v", got)
	}
	// A confirmed codex defect wins even when the plain worker never started.
	if got := verdict.AnalyzeClaude(limitStream(), []launch.Record{record, codexRecord},
		[]verdict.Subagent{dropped}, "", true); got.Status != verdict.Fail {
		t.Errorf("a defect during a limit = %+v", got)
	}
}

func TestExitCodesFollowTheVerdict(t *testing.T) {
	for status, code := range map[verdict.Status]int{
		verdict.Pass: 0, verdict.Fail: 1, verdict.Blocked: 2, verdict.Partial: 3,
	} {
		if got := verdict.ExitCode(status); got != code {
			t.Errorf("ExitCode(%s) = %d, want %d", status, got, code)
		}
	}
}
