package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/fake"
	"github.com/hironow/dotfiles/tools/jev/internal/launch"
	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// finalMessage is where the first Codex run of a test leaves its answer.
const finalMessage = "/tmp/jev-codex-1/final-message.txt"

func TestAFailedCodexRunSaysWhy(t *testing.T) {
	m := newMachine()
	m.host.Says("codex", fake.Result{Code: 7, Stderr: "usage limit reached\n"})

	if code := m.run([]string{"codex-exec"}, strings.NewReader("fix it")); code != 7 {
		t.Fatalf("exit = %d, want Codex's own 7", code)
	}
	if !strings.Contains(m.err.String(), "usage limit reached") {
		t.Fatalf("stderr = %q, want what Codex said", m.err)
	}
	if m.out.Len() != 0 {
		t.Fatalf("stdout = %q, want nothing: it is read as the worker's answer", m.out)
	}
}

func TestACodexRunThatCannotStartSaysWhy(t *testing.T) {
	m := newMachine()
	m.host.Says("codex", fake.Result{Code: -1, Err: errors.New("not found")})

	if code := m.run([]string{"codex-exec"}, strings.NewReader("fix it")); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if !strings.Contains(m.err.String(), "not found") {
		t.Fatalf("stderr = %q, want why", m.err)
	}
}

func TestACodexWorkerMayTakeAsLongAsItNeeds(t *testing.T) {
	m := newMachine()
	m.files.Put(finalMessage, "done\n")

	if code := m.run([]string{"codex-exec", "--sandbox", "workspace-write"}, strings.NewReader("fix it")); code != 0 {
		t.Fatalf("exit = %d, want 0\n%s", code, m.err)
	}
	if m.out.String() != "done" {
		t.Fatalf("stdout = %q, want the final message", m.out)
	}
	call := m.host.Calls[0]
	if call.Timeout != 0 {
		t.Fatalf("the run is stopped after %v", call.Timeout)
	}
	if call.Stdin != "fix it" || !hasPair(call.Command, "-s", "workspace-write") {
		t.Fatalf("call = %+v", call)
	}
	if len(m.files.Removed) != 1 {
		t.Fatal("the scratch directory was left behind")
	}
}

// Several Codex workers start at once all the time. Each one has to find the
// proxy that is ready, whoever holds the launch lock.
func TestACodexWorkerGoesThroughTheReadyProxy(t *testing.T) {
	m := withHeadroom()
	m.proxy.Busy = true
	m.proxy.Records[m.recordKey()] = proxy.WriteRecord(5555, m.clock.Now())
	m.proxy.Healthy = 5555
	m.files.Put(finalMessage, "done")

	if code := m.run([]string{"codex-exec"}, strings.NewReader("fix it")); code != 0 {
		t.Fatalf("exit = %d, want 0\n%s", code, m.err)
	}
	call := m.host.Calls[0]
	if call.Env["OPENAI_BASE_URL"] != "http://127.0.0.1:5555/v1" {
		t.Fatalf("OPENAI_BASE_URL = %q, want the ready proxy", call.Env["OPENAI_BASE_URL"])
	}
	if !hasPair(call.Command, "-c", `openai_base_url="http://127.0.0.1:5555/v1"`) {
		t.Fatalf("command = %v, want the ready proxy", call.Command)
	}
}

// A prompt that was cut would be a different task.
func TestAPromptThatIsTooLongIsRefusedNotCut(t *testing.T) {
	m := newMachine()
	if code := m.run([]string{"codex-exec"}, strings.NewReader(strings.Repeat("a", maxInput+1))); code != 1 {
		t.Fatalf("exit = %d, want 1", code)
	}
	if len(m.host.Calls) != 0 {
		t.Fatal("Codex was started with part of the prompt")
	}
	if !strings.Contains(m.err.String(), "4 MiB") {
		t.Fatalf("stderr = %q, want the limit", m.err)
	}

	m = newMachine()
	m.files.Put(finalMessage, "done")
	if code := m.run([]string{"codex-exec"}, strings.NewReader(strings.Repeat("a", maxInput))); code != 0 {
		t.Fatalf("exit = %d: a prompt of exactly the limit was refused", code)
	}
}

func TestACodexWorkerWithAnUnknownSandboxIsRefused(t *testing.T) {
	m := newMachine()
	if code := m.run([]string{"codex-exec", "--sandbox", "none"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(m.err.String(), launch.Sandboxes()[0]) {
		t.Fatalf("stderr = %q, want the sandboxes there are", m.err)
	}
}
