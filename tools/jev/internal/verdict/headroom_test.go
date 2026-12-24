package verdict_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
	"github.com/hironow/dotfiles/tools/jev/internal/verdict"
)

func exit(code int) *int { return &code }

func TestAnalyzePi(t *testing.T) {
	high := verdict.WorkerMeta{Agent: "worker", Model: "anthropic/claude-sonnet-5-5:high", ExitCode: exit(0)}
	medium := verdict.WorkerMeta{Agent: "worker", Model: "anthropic/claude-sonnet-5-5:medium", ExitCode: exit(0)}
	for name, c := range map[string]struct {
		code   int
		stderr string
		metas  []verdict.WorkerMeta
		calls  int
		errors []string
		want   verdict.Status
		reason string
	}{
		"a worker ran at the picked effort":  {0, "", []verdict.WorkerMeta{high}, 1, nil, verdict.Pass, "high"},
		"a worker ran at the session effort": {0, "", []verdict.WorkerMeta{medium}, 1, nil, verdict.Partial, "cannot be told apart"},
		"no worker, and no subagent call":    {0, "", nil, 0, nil, verdict.Blocked, "no subagent call"},
		"no worker although one was called":  {0, "", nil, 1, nil, verdict.Fail, "no worker ran"},
		"a usage limit in the transcript":    {0, "", nil, 1, []string{"error 429 from the provider"}, verdict.Blocked, "usage limit"},
		"a usage limit on standard error":    {1, "rate_limit", nil, 1, nil, verdict.Blocked, "usage limit"},
		"an old pi-background-tasks":         {0, "", nil, 1, []string{"no Claude Code model policy"}, verdict.Blocked, "2.6.9"},
		"a model without the effort suffix": {0, "", []verdict.WorkerMeta{
			{Agent: "worker", Model: "anthropic/claude-sonnet-5-5", ExitCode: exit(0)},
		}, 1, nil, verdict.Fail, "without a Jev effort suffix"},
		"a worker that did not finish": {0, "", []verdict.WorkerMeta{
			{Agent: "worker", Model: "anthropic/claude-sonnet-5-5:high", ExitCode: exit(2)},
		}, 1, nil, verdict.Fail, "did not finish"},
		"a worker with no exit code at all": {0, "", []verdict.WorkerMeta{
			{Agent: "worker", Model: "anthropic/claude-sonnet-5-5:high"},
		}, 1, nil, verdict.Fail, "did not finish"},
	} {
		t.Run(name, func(t *testing.T) {
			got := verdict.AnalyzePi(c.code, c.stderr, c.metas, c.calls, c.errors)
			if got.Status != c.want || !strings.Contains(got.Reason, c.reason) {
				t.Errorf("report = %+v, want %s mentioning %q", got, c.want, c.reason)
			}
		})
	}
}

func TestOnlyThisRunsSessionCounts(t *testing.T) {
	if !verdict.SameSession("jev-pi-verify-1", "jev-pi-verify-1") {
		t.Error("this run's own session was skipped")
	}
	// A directory whose name merely contains this one belongs to another run.
	if verdict.SameSession("jev-pi-verify-1-old", "jev-pi-verify-1") {
		t.Error("another run's session was counted")
	}
}

func userRequest(text string) []verdict.Message {
	return []verdict.Message{{Role: "user", Content: text}}
}

func TestFirstUserTextReadsBothShapes(t *testing.T) {
	blocks := []verdict.Message{
		{Role: "system", Content: "ignored"},
		{Role: "user", Content: []any{map[string]any{"text": "one"}, map[string]any{"text": "two"}}},
	}
	if got := verdict.FirstUserText(blocks); got != "one two" {
		t.Errorf("FirstUserText = %q", got)
	}
	if got := verdict.FirstUserText(userRequest("plain")); got != "plain" {
		t.Errorf("FirstUserText = %q", got)
	}
	if got := verdict.FirstUserText(nil); got != "" {
		t.Errorf("FirstUserText = %q, want empty", got)
	}
}

func TestAnalyzeHeadroom(t *testing.T) {
	agentCall := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Agent","input":{}}]}}`
	both := [][]verdict.Message{userRequest(verdict.Main + " go"), userRequest(verdict.Worker + " reply")}
	for name, c := range map[string]struct {
		stream  []string
		records []launch.Record
		proxied [][]verdict.Message
		want    verdict.Status
		reason  string
	}{
		"the session and its worker both went through": {
			[]string{agentCall}, []launch.Record{record}, both, verdict.Pass, "both went through",
		},
		"no worker was launched at all": {
			nil, nil, both, verdict.Blocked, "launched no worker",
		},
		"the session did not reach the proxy": {
			[]string{agentCall},
			[]launch.Record{record},
			[][]verdict.Message{userRequest(verdict.Worker)},
			verdict.Fail, "no request of the session",
		},
		"the hook recorded no rewrite": {
			[]string{agentCall},
			nil,
			[][]verdict.Message{userRequest(verdict.Main)},
			verdict.Fail, "no rewrite",
		},
		"the worker went around the proxy": {
			[]string{agentCall},
			[]launch.Record{record},
			[][]verdict.Message{userRequest(verdict.Main)},
			verdict.Fail, "worker's requests",
		},
		"a usage limit": {limitStream(), []launch.Record{record}, both, verdict.Blocked, "usage limit"},
	} {
		t.Run(name, func(t *testing.T) {
			got := verdict.AnalyzeHeadroom(c.stream, c.records, c.proxied)
			if got.Status != c.want || !strings.Contains(got.Reason, c.reason) {
				t.Errorf("report = %+v, want %s mentioning %q", got, c.want, c.reason)
			}
		})
	}
}

func TestTheCodexVerdictReadsTheProxyLogOnly(t *testing.T) {
	tagged := verdict.ReadRows([]string{`{"tags":{"client":"codex"}}`})
	marked := verdict.ReadRows([]string{`{"request_messages":[{"role":"user","content":"` + verdict.Codex + ` go"}]}`})
	other := verdict.ReadRows([]string{`{"request_messages":[{"role":"user","content":"something else"}]}`, "not JSON"})
	for name, c := range map[string]struct {
		code   int
		final  string
		stderr string
		rows   []verdict.Row
		want   verdict.Status
	}{
		"the runner tagged its request":     {0, "OK", "", tagged, verdict.Pass},
		"the request carries the marker":    {0, "OK", "", marked, verdict.Pass},
		"nothing of the worker was proxied": {0, "OK", "", other, verdict.Fail},
		"the runner failed":                 {1, "OK", "", tagged, verdict.Fail},
		"the runner wrote no final message": {0, "  ", "", tagged, verdict.Fail},
		"a Codex usage limit":               {1, "", "hit a usage limit", tagged, verdict.Blocked},
	} {
		t.Run(name, func(t *testing.T) {
			if got := verdict.AnalyzeCodexRun(c.code, c.final, c.stderr, c.rows); got.Status != c.want {
				t.Errorf("report = %+v, want %s", got, c.want)
			}
		})
	}
}

// Only the Codex client's own requests count. Another client's request through
// the same proxy says nothing about the Codex worker.
func TestAnotherClientsProxiedRequestIsNotTheCodexWorkers(t *testing.T) {
	rows := verdict.ReadRows([]string{`{"tags":{"client":"claude"}}`})
	got := verdict.AnalyzeCodexRun(0, "OK", "", rows)
	if got.Status != verdict.Fail || !strings.Contains(got.Reason, "did not go through the proxy") {
		t.Fatalf("report = %+v, want a failure", got)
	}
}

// A run that merely failed is not a usage limit. Only the provider's own
// wording says one stopped the session; otherwise a defect would be excused.
func TestAFailedPiRunWithoutALimitIsStillAFailure(t *testing.T) {
	got := verdict.AnalyzePi(1, "the session crashed", nil, 2, nil)
	if got.Status != verdict.Fail || !strings.Contains(got.Reason, "no worker ran") {
		t.Fatalf("report = %+v, want a failure", got)
	}
}

// The evidence names each worker as it was recorded, so the operator can match
// it against the session; only a field the record left empty reads as unknown.
func TestThePiEvidenceNamesTheWorkerAsItWasRecorded(t *testing.T) {
	metas := []verdict.WorkerMeta{
		{Agent: "worker", Model: "anthropic/claude-sonnet-5-5", ExitCode: exit(0)},
	}
	got := verdict.AnalyzePi(0, "", metas, 1, nil)
	if len(got.Evidence) != 1 || got.Evidence[0] != "worker worker: anthropic/claude-sonnet-5-5 (exit 0)" {
		t.Fatalf("evidence = %q", got.Evidence)
	}
	// The model is named in the reason too, so the operator sees what ran.
	if !strings.Contains(got.Reason, "anthropic/claude-sonnet-5-5") {
		t.Fatalf("reason = %q, want the model named", got.Reason)
	}
	unknown := []verdict.WorkerMeta{{Model: "x:high", ExitCode: exit(0)}}
	if got := verdict.AnalyzePi(0, "", unknown, 1, nil); got.Evidence[0] != "worker ?: x:high (exit 0)" {
		t.Fatalf("evidence = %q, want the missing agent shown as unknown", got.Evidence)
	}
}

// The runner's own wording about a port is not evidence of routing: only the
// proxy's record says where a request went.
func TestTheCodexVerdictIgnoresTheRunnersWording(t *testing.T) {
	rows := verdict.ReadRows([]string{`{"tags":{"client":"codex"}}`})
	with := verdict.AnalyzeCodexRun(0, "OK", "reusing 127.0.0.1:4321", rows)
	without := verdict.AnalyzeCodexRun(0, "OK", "", rows)
	if with.Status != without.Status || with.Status != verdict.Pass {
		t.Errorf("with = %+v, without = %+v", with, without)
	}
}

func TestRtkCommands(t *testing.T) {
	for name, c := range map[string]struct {
		out  string
		want int
		read bool
	}{
		"a count":         {`{"summary":{"total_commands":3}}`, 3, true},
		"no commands yet": {`{"summary":{"total_commands":0}}`, 0, true},
		"no summary":      {`{}`, 0, false},
		"not a number":    {`{"summary":{"total_commands":"3"}}`, 0, false},
		"not JSON":        {`oops`, 0, false},
		"nothing at all":  {``, 0, false},
	} {
		t.Run(name, func(t *testing.T) {
			got, read := verdict.RtkCommands(c.out)
			if got != c.want || read != c.read {
				t.Errorf("RtkCommands = (%d, %v), want (%d, %v)", got, read, c.want, c.read)
			}
		})
	}
}

func TestAnalyzeRtk(t *testing.T) {
	bash := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{}}]}}`
	proxied := [][]verdict.Message{userRequest(verdict.Rtk + " go")}
	for name, c := range map[string]struct {
		stream   []string
		proxied  [][]verdict.Message
		commands int
		want     verdict.Status
		reason   string
	}{
		"both went through":         {[]string{bash}, proxied, 2, verdict.Pass, "through rtk"},
		"no Bash command ran":       {nil, proxied, 2, verdict.Blocked, "no Bash"},
		"rtk could not be read":     {[]string{bash}, proxied, verdict.Unknown, verdict.Blocked, "could not be read"},
		"nothing reached the proxy": {[]string{bash}, nil, 2, verdict.Fail, "no request of the session"},
		"Bash went around rtk":      {[]string{bash}, proxied, 0, verdict.Fail, "did not go through rtk"},
	} {
		t.Run(name, func(t *testing.T) {
			got := verdict.AnalyzeRtk(c.stream, c.proxied, c.commands)
			if got.Status != c.want || !strings.Contains(got.Reason, c.reason) {
				t.Errorf("report = %+v, want %s mentioning %q", got, c.want, c.reason)
			}
		})
	}
}

// A name on its own is not a tool call: only a block the host marked as one
// shows that the model really ran the tool.
func TestOnlyARealToolCallCountsAsRunningBash(t *testing.T) {
	named := []string{`{"type":"assistant","message":{"content":[{"type":"text","name":"Bash"}]}}`}
	proxied := [][]verdict.Message{userRequest(verdict.Rtk + " go")}
	got := verdict.AnalyzeRtk(named, proxied, 2)
	if got.Status != verdict.Blocked || !strings.Contains(got.Reason, "no Bash") {
		t.Fatalf("report = %+v, want blocked", got)
	}
}

// rtk's own count is evidence, so it is reported as the number it was, and
// only a count that could not be read at all reads as none.
func TestTheRtkEvidenceCarriesTheCountItRead(t *testing.T) {
	bash := `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash","input":{}}]}}`
	proxied := [][]verdict.Message{userRequest(verdict.Rtk + " go")}
	counted := verdict.AnalyzeRtk([]string{bash}, proxied, 3)
	if len(counted.Evidence) != 2 || counted.Evidence[1] != "rtk commands in the session's dir: 3" {
		t.Fatalf("evidence = %q", counted.Evidence)
	}
	unread := verdict.AnalyzeRtk([]string{bash}, proxied, verdict.Unknown)
	if unread.Evidence[1] != "rtk commands in the session's dir: none" {
		t.Fatalf("evidence = %q", unread.Evidence)
	}
}

func TestRequestsKeepOnlyTheRowsThatCarryMessages(t *testing.T) {
	rows := verdict.ReadRows([]string{
		`{"tags":{"client":"codex"}}`,
		`{"request_messages":[{"role":"user","content":"hello"}]}`,
		`{"request_messages":"not a list"}`,
		`broken`,
	})
	if len(rows) != 3 {
		t.Fatalf("read %d rows, want 3", len(rows))
	}
	requests := verdict.Requests(rows)
	if len(requests) != 1 || verdict.FirstUserText(requests[0]) != "hello" {
		t.Errorf("requests = %v", requests)
	}
}
