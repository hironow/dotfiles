package verdict_test

import (
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/verdict"
)

func TestSessionIDIsTheFirstOneTheHostReported(t *testing.T) {
	lines := []string{"not json", `{"type":"system"}`, `{"session_id":"abc"}`, `{"session_id":"def"}`}
	if got := verdict.SessionID(lines); got != "abc" {
		t.Fatalf("session id = %q, want abc", got)
	}
	if got := verdict.SessionID([]string{`{"type":"result"}`}); got != "" {
		t.Fatalf("session id = %q, want none", got)
	}
}

func TestReadSubagentTakesTheEffortAndTheCommands(t *testing.T) {
	meta := `{"agentType":"general-purpose","name":"probe"}`
	transcript := []string{
		`{"type":"assistant","effort":"high"}`,
		`{"type":"user","effort":"low"}`,
		`{"type":"assistant","message":{"content":[{"name":"Bash","input":{"command":"ls -la"}}]}}`,
		`{"type":"assistant","effort":7}`,
		"broken",
	}
	got := verdict.ReadSubagent(meta, transcript)
	if got.AgentType != "general-purpose" || got.Name != "probe" {
		t.Fatalf("sidecar = %+v", got)
	}
	if len(got.Efforts) != 1 || got.Efforts[0] != "high" {
		t.Fatalf("efforts = %v, want [high]", got.Efforts)
	}
	if len(got.Commands) != 1 || got.Commands[0] != "ls -la" {
		t.Fatalf("commands = %v, want [ls -la]", got.Commands)
	}
}

func TestReadSubagentWithoutASidecar(t *testing.T) {
	got := verdict.ReadSubagent("", []string{`{"type":"assistant","effort":"medium"}`})
	if got.AgentType != "" || got.Name != "" {
		t.Fatalf("sidecar = %+v, want empty", got)
	}
	if len(got.Efforts) != 1 {
		t.Fatalf("efforts = %v", got.Efforts)
	}
}

// An empty string is not a recorded effort: a worker that recorded nothing
// must not look like one that recorded "".
func TestAnEmptyEffortIsNoRecordedEffort(t *testing.T) {
	got := verdict.ReadSubagent("", []string{`{"type":"assistant","effort":""}`})
	if len(got.Efforts) != 0 {
		t.Fatalf("efforts = %v, want none", got.Efforts)
	}
}

func TestReadWorkerMetaRefusesWhatIsNotARecord(t *testing.T) {
	meta, ok := verdict.ReadWorkerMeta(`{"agent":"worker","model":"x:high","exitCode":0}`)
	if !ok || meta.Agent != "worker" || meta.Model != "x:high" || meta.ExitCode == nil || *meta.ExitCode != 0 {
		t.Fatalf("meta = %+v, ok = %v", meta, ok)
	}
	if _, ok := verdict.ReadWorkerMeta("["); ok {
		t.Fatal("a broken record was read as one")
	}
}

func TestSubagentCallsCountsOnlyTheSubagentTool(t *testing.T) {
	lines := []string{
		`{"message":{"content":[{"type":"toolCall","name":"subagent"},{"type":"toolCall","name":"bash"}]}}`,
		`{"message":{"content":[{"type":"text","name":"subagent"}]}}`,
		`{"message":{"content":[{"type":"toolCall","name":"subagent"}]}}`,
		"broken",
	}
	if got := verdict.SubagentCalls(lines); got != 2 {
		t.Fatalf("calls = %d, want 2", got)
	}
}

func TestSessionErrorsKeepsOnlyTheProviderErrors(t *testing.T) {
	lines := []string{
		`{"message":{"role":"assistant","stopReason":"error","errorMessage":"429 rate limit"}}`,
		`{"message":{"role":"assistant","stopReason":"end_turn","errorMessage":"ignored"}}`,
		`{"message":{"role":"user","stopReason":"error","errorMessage":"ignored"}}`,
		`{"message":{"role":"assistant","stopReason":"error","errorMessage":7}}`,
	}
	got := verdict.SessionErrors(lines)
	if len(got) != 1 || got[0] != "429 rate limit" {
		t.Fatalf("errors = %v", got)
	}
}

// An error entry with no message says nothing, so it must not be counted as a
// provider error: an empty one would make a session look like it was stopped.
func TestAnEmptyProviderErrorIsNoError(t *testing.T) {
	lines := []string{`{"message":{"role":"assistant","stopReason":"error","errorMessage":""}}`}
	if got := verdict.SessionErrors(lines); len(got) != 0 {
		t.Fatalf("errors = %v, want none", got)
	}
}
