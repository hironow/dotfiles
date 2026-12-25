package main

import (
	"strings"
	"testing"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
)

// answer runs the hook on one delegated call and reads what it wrote back.
func answer(t *testing.T, m *machine, payload string) map[string]any {
	t.Helper()
	if code := m.run([]string{"hook", "agent"}, strings.NewReader(payload)); code != 0 {
		t.Fatalf("exit = %d, want 0: the hook must never stop a session", code)
	}
	if m.out.Len() == 0 {
		return nil
	}
	var event launch.HookEvent
	if err := json.Unmarshal(m.out.Bytes(), &event); err != nil {
		t.Fatalf("the hook wrote %q: %v", m.out, err)
	}
	return event.Output.UpdatedInput
}

const (
	workerCall = `{"tool_name":"Agent","tool_input":{"prompt":"write a lock","subagent_type":"general-purpose"}}`
	codexCall  = `{"tool_name":"Agent","tool_input":{"prompt":"write a lock","subagent_type":"codex:codex-rescue"}}`
)

func TestTheHookMovesAWorkerOntoTheEffortJevPicked(t *testing.T) {
	m := newMachine()
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"
	m.Environ["JEV_HOOK_LOG"] = "/tmp/hook.log"
	m.oracle.Answers = hard

	if got := answer(t, m, workerCall); got["subagent_type"] != "worker-high" {
		t.Fatalf("the call became %v, want worker-high", got)
	}
	log := m.files.Text["/tmp/hook.log"]
	if !strings.Contains(log, `"to":"worker-high"`) || strings.Contains(log, "write a lock") {
		t.Fatalf("log = %q, want the move and never the prompt", log)
	}
}

func TestTheHookGivesACodexWorkerItsModelAndEffort(t *testing.T) {
	m := newMachine()
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"

	got := answer(t, m, codexCall)
	prompt, _ := got["prompt"].(string)
	if !strings.HasPrefix(prompt, "--model gpt-") || !strings.HasSuffix(prompt, " write a lock") {
		t.Fatalf("prompt = %q, want the flags in front of it", prompt)
	}
}

// Without a key there is no Jev to ask, so the session's own choice stands.
func TestWithoutAKeyTheHookLeavesEveryCallAlone(t *testing.T) {
	for name, call := range map[string]string{"a worker": workerCall, "a Codex worker": codexCall} {
		t.Run(name, func(t *testing.T) {
			m := newMachine()
			if got := answer(t, m, call); got != nil {
				t.Fatalf("the call became %v, want it left alone", got)
			}
			if len(m.oracle.Asked) != 0 {
				t.Fatal("Jev was asked without a key")
			}
		})
	}
}

func TestTheHookNotesACallItCannotRead(t *testing.T) {
	for name, payload := range map[string]string{
		"not JSON":     "{ not json",
		"far too long": strings.Repeat(" ", maxInput) + workerCall,
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine()
			m.Environ["TYPESAFE_API_KEY"] = "secret-key"
			m.Environ["JEV_HOOK_LOG"] = "/tmp/hook.log"
			if got := answer(t, m, payload); got != nil {
				t.Fatalf("the call became %v", got)
			}
			if log := m.files.Text["/tmp/hook.log"]; !strings.Contains(log, "hook-error") {
				t.Fatalf("log = %q, want why nothing was done", log)
			}
		})
	}
}
