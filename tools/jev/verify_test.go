package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/fake"
)

// The live checks reach the owner's account, so they cannot run here. These
// tests drive them through the fakes instead: every host, file and proxy is
// answered from memory, and what the check reports is read back from its own
// output.

// verifying is a machine with a claude on PATH and nothing else.
func verifying(t *testing.T) *machine {
	t.Helper()
	m := newMachine()
	m.host.Install("claude", "/usr/bin/claude")
	return m
}

// said is everything the check printed, as one string.
func (m *machine) said() string { return m.out.String() }

const (
	claudeStream = `{"type":"system","session_id":"sess-1"}
{"type":"result","is_error":false,"result":"DONE"}`
	// The sidecar and transcript of one plain worker that recorded high.
	workerMeta       = `{"agentType":"worker-high"}`
	workerTranscript = `{"type":"assistant","effort":"high"}`
	// The Codex worker's transcript: it ran the companion with Jev's choice.
	codexMeta       = `{"agentType":"codex:codex-rescue"}`
	codexTranscript = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash",` +
		`"input":{"command":"node /opt/codex-companion.mjs task --model gpt-6.1-sol --effort high"}}]}}`
	plainRewrite = `{"effort":"high","from":"general-purpose","to":"worker-high"}`
	codexRewrite = `{"kind":"codex-rescue","model":"gpt-6.1-sol","effort":"high"}`
)

// claudeRun writes everything one `jev verify claude` reads: the hook's log and
// the two sidecars and transcripts of the session's workers.
func (m *machine) claudeRun(plainAgentType string) {
	m.host.Says("claude", fake.Result{Stdout: claudeStream})
	m.files.Put("/tmp/jev-verify-1/hook.log", plainRewrite+"\n"+codexRewrite+"\n")
	subagents := filepath.Join(home, ".claude", "projects", "proj", "sess-1", "subagents")
	m.files.Put(filepath.Join(subagents, "agent-1.meta.json"), `{"agentType":"`+plainAgentType+`"}`)
	m.files.Put(filepath.Join(subagents, "agent-1.jsonl"), workerTranscript)
	m.files.Put(filepath.Join(subagents, "agent-2.meta.json"), codexMeta)
	m.files.Put(filepath.Join(subagents, "agent-2.jsonl"), codexTranscript)
}

func TestVerifyClaudePassesWhenTheWorkerRanAtTheEffortTheHookChose(t *testing.T) {
	m := verifying(t)
	m.claudeRun("worker-high")

	if code := m.run([]string{"verify", "claude"}, strings.NewReader("")); code != 0 {
		t.Fatalf("exit = %d, want 0\n%s%s", code, m.said(), m.err)
	}
	if !strings.Contains(m.said(), "PASS: a plain worker ran as worker-high at effort high") {
		t.Fatalf("output = %q", m.said())
	}
	if !strings.Contains(m.said(), "the codex flags reached codex-companion") {
		t.Fatalf("output = %q, want the Codex half reported too", m.said())
	}
	if !strings.Contains(m.said(), "  plain worker-high: recorded effort [high]") {
		t.Fatalf("output = %q, want the evidence indented", m.said())
	}
}

func TestVerifyClaudeFailsWhenThePlainWorkerRanAsAnotherType(t *testing.T) {
	m := verifying(t)
	m.claudeRun("general-purpose")

	if code := m.run([]string{"verify", "claude"}, strings.NewReader("")); code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "FAIL: the hook chose worker-high but the plain worker ran as") {
		t.Fatalf("output = %q", m.said())
	}
}

func TestVerifyClaudeFailsWhenTheHostDoesNotRun(t *testing.T) {
	m := verifying(t)
	m.host.Says("claude", fake.Result{Err: errors.New("timed out")})

	if code := m.run([]string{"verify", "claude"}, strings.NewReader("")); code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "FAIL: Claude Code did not run (timed out)") {
		t.Fatalf("output = %q", m.said())
	}
}

func TestVerifyClaudeFailsWhenTheHookRecordedNothing(t *testing.T) {
	m := verifying(t)
	m.host.Says("claude", fake.Result{Stdout: claudeStream})

	if code := m.run([]string{"verify", "claude"}, strings.NewReader("")); code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "FAIL: the hook never recorded a rewrite") {
		t.Fatalf("output = %q", m.said())
	}
}

func TestVerifyPiIsBlockedWithoutAKey(t *testing.T) {
	m := verifying(t)

	if code := m.run([]string{"verify", "pi"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "BLOCKED: no TYPESAFE_API_KEY") {
		t.Fatalf("output = %q", m.said())
	}
}

func TestVerifyPiIsBlockedWhenTheExtensionIsNotInstalled(t *testing.T) {
	m := verifying(t)
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"

	if code := m.run([]string{"verify", "pi"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "BLOCKED: the Jev Pi extension is not installed") {
		t.Fatalf("output = %q", m.said())
	}
}

// piReady puts the extension in place and a Pi on PATH that reports a provider.
func (m *machine) piReady() {
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"
	const text = "// jev sonnet fallback\n"
	m.files.Put(filepath.Join(checkout, "config/pi/extensions/jev-sonnet-fallback.ts"), text)
	m.files.Put(filepath.Join(home, ".pi/agent/extensions/jev-sonnet-fallback.ts"), text)
	m.host.Install("pi", "/usr/bin/pi")
	m.host.Says("pi", fake.Result{Stdout: "ready"})
}

func TestVerifyPiPassesWhenAWorkerRanAboveTheSessionEffort(t *testing.T) {
	m := verifying(t)
	m.piReady()
	m.files.Put(filepath.Join(home, ".pi/agent/sessions/jev-pi-verify-1/subagent-artifacts/w_meta.json"),
		`{"agent":"worker","model":"claude-sonnet-5-5:high","exitCode":0}`)

	if code := m.run([]string{"verify", "pi"}, strings.NewReader("")); code != 0 {
		t.Fatalf("exit = %d, want 0\n%s%s", code, m.said(), m.err)
	}
	if !strings.Contains(m.said(), "PASS: a worker ran at the effort Jev picked") {
		t.Fatalf("output = %q", m.said())
	}
	if !strings.Contains(m.said(), "session route: github-copilot/claude-sonnet-5.5 at medium (attempt 1)") {
		t.Fatalf("output = %q, want the route as the first evidence", m.said())
	}
}

func TestVerifyPiRerunsOnceWhenNothingWasRecorded(t *testing.T) {
	m := verifying(t)
	m.piReady()

	if code := m.run([]string{"verify", "pi"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "BLOCKED: the session made no subagent call") {
		t.Fatalf("output = %q", m.said())
	}
	if !strings.Contains(m.said(), "(attempt 2)") {
		t.Fatalf("output = %q, want the second attempt reported", m.said())
	}
	if m.files.Temp != 2 {
		t.Fatalf("scratch directories = %d, want the probe run twice", m.files.Temp)
	}
}

func TestVerifyPiFailsWhenTheWorkerCarriedNoEffortSuffix(t *testing.T) {
	m := verifying(t)
	m.piReady()
	m.files.Put(filepath.Join(home, ".pi/agent/sessions/jev-pi-verify-1/subagent-artifacts/w_meta.json"),
		`{"agent":"worker","model":"claude-sonnet-5-5","exitCode":0}`)

	if code := m.run([]string{"verify", "pi"}, strings.NewReader("")); code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "FAIL: a worker ran as claude-sonnet-5-5 without a Jev effort suffix") {
		t.Fatalf("output = %q", m.said())
	}
}

func TestVerifyHeadroomIsBlockedWhenHeadroomIsNotInstalled(t *testing.T) {
	m := verifying(t)

	if code := m.run([]string{"verify", "headroom"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2\n%s", code, m.said())
	}
	for _, target := range []string{"claude", "codex", "rtk"} {
		if !strings.Contains(m.said(), target+": BLOCKED: headroom not found") {
			t.Fatalf("output = %q, want a line for %s", m.said(), target)
		}
	}
}

func TestVerifyHeadroomClaudeIsBlockedWithoutAKey(t *testing.T) {
	m := verifying(t)
	m.host.Install("headroom", "/usr/bin/headroom")

	if code := m.run([]string{"verify", "headroom", "claude"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "claude: BLOCKED: no TYPESAFE_API_KEY") {
		t.Fatalf("output = %q", m.said())
	}
	if m.proxy.Started != nil {
		t.Fatal("a proxy was started although the check could not run")
	}
}

// proxied puts a headroom proxy on PATH that answers on the port the fake
// hands out, and writes the request log the check reads back.
func (m *machine) proxied(rows ...string) {
	m.host.Install("headroom", "/usr/bin/headroom")
	m.proxy.Healthy = m.proxy.Port
	m.files.Put("/tmp/jev-headroom-verify-1/requests.jsonl", strings.Join(rows, "\n")+"\n")
}

func userRow(marker string) string {
	return `{"request_messages":[{"role":"user","content":"` + marker + ` do the thing"}]}`
}

func TestVerifyHeadroomClaudePassesWhenTheSessionAndItsWorkerAreProxied(t *testing.T) {
	m := verifying(t)
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"
	m.proxied(userRow("JEV-HEADROOM-MAIN"), userRow("JEV-HEADROOM-WORKER"))
	m.files.Put("/tmp/jev-headroom-verify-1/hook.log", plainRewrite+"\n")

	if code := m.run([]string{"verify", "headroom", "claude"}, strings.NewReader("")); code != 0 {
		t.Fatalf("exit = %d, want 0\n%s%s", code, m.said(), m.err)
	}
	if !strings.Contains(m.said(), "claude: PASS: the session and its worker both went through headroom") {
		t.Fatalf("output = %q", m.said())
	}
	if !strings.Contains(m.said(), "proxied requests: 2 (session 1, worker 1)") {
		t.Fatalf("output = %q, want the counted evidence", m.said())
	}
	if m.proxy.Started == nil || !m.proxy.Running.Stopped {
		t.Fatal("the check's own proxy was not started and stopped")
	}
}

func TestVerifyHeadroomClaudeFailsWhenTheWorkerMissedTheProxy(t *testing.T) {
	m := verifying(t)
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"
	m.proxied(userRow("JEV-HEADROOM-MAIN"))
	m.files.Put("/tmp/jev-headroom-verify-1/hook.log", plainRewrite+"\n")

	if code := m.run([]string{"verify", "headroom", "claude"}, strings.NewReader("")); code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "FAIL: the worker's requests did not go through the proxy") {
		t.Fatalf("output = %q", m.said())
	}
}

func TestVerifyHeadroomFailsWhenTheProxyNeverGetsReady(t *testing.T) {
	m := verifying(t)
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"
	m.host.Install("headroom", "/usr/bin/headroom")
	// No healthy port: the proxy never answers.

	if code := m.run([]string{"verify", "headroom", "claude"}, strings.NewReader("")); code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "FAIL: the headroom proxy did not get ready on 4000") {
		t.Fatalf("output = %q", m.said())
	}
	waited := m.clock.Slept[0]
	for _, d := range m.clock.Slept[1:] {
		waited += d
	}
	// The last poll may fall one interval past the limit, and the stop waits a second.
	if waited > proxyWait+readyPoll+1000000000 {
		t.Fatalf("waited %v, longer than the limit %v", waited, proxyWait)
	}
}

func TestVerifyHeadroomCodexPassesWhenTheRunnerWentThroughTheProxy(t *testing.T) {
	m := verifying(t)
	m.proxied(`{"tags":{"client":"codex"}}`)
	m.host.Says("jev", fake.Result{Stdout: "OK"})

	if code := m.run([]string{"verify", "headroom", "codex"}, strings.NewReader("")); code != 0 {
		t.Fatalf("exit = %d, want 0\n%s%s", code, m.said(), m.err)
	}
	if !strings.Contains(m.said(), "codex: PASS: the Codex worker went through headroom") {
		t.Fatalf("output = %q", m.said())
	}
	if len(m.proxy.Records) != 1 {
		t.Fatalf("records = %v, want the check's own port recorded once", m.proxy.Records)
	}
	// The runner goes direct unless its launch asks, so the check has to ask.
	if got := m.host.Calls[len(m.host.Calls)-1].Env["JEV_HEADROOM"]; got != "on" {
		t.Fatalf("JEV_HEADROOM = %q for the runner, want on", got)
	}
}

func TestVerifyHeadroomCodexFailsWhenTheRunnerMissedTheProxy(t *testing.T) {
	m := verifying(t)
	m.proxied(`{"tags":{"client":"claude"}}`)
	m.host.Says("jev", fake.Result{Stdout: "OK"})

	if code := m.run([]string{"verify", "headroom", "codex"}, strings.NewReader("")); code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "FAIL: the Codex worker's requests did not go through the proxy") {
		t.Fatalf("output = %q", m.said())
	}
}

func TestVerifyHeadroomRtkIsBlockedWhenRtkIsNotInstalled(t *testing.T) {
	m := verifying(t)
	m.host.Install("headroom", "/usr/bin/headroom")

	if code := m.run([]string{"verify", "headroom", "rtk"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "rtk: BLOCKED: rtk not found") {
		t.Fatalf("output = %q", m.said())
	}
}

const bashStream = `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Bash"}]}}`

func TestVerifyHeadroomRtkPassesWhenTheSessionAndItsBashAreCounted(t *testing.T) {
	m := verifying(t)
	m.proxied(userRow("JEV-HEADROOM-RTK"))
	m.host.Install("rtk", "/usr/bin/rtk")
	m.host.Says("claude", fake.Result{Stdout: bashStream})
	m.host.Says("rtk", fake.Result{Stdout: `{"summary":{"total_commands":3}}`})

	if code := m.run([]string{"verify", "headroom", "rtk"}, strings.NewReader("")); code != 0 {
		t.Fatalf("exit = %d, want 0\n%s%s", code, m.said(), m.err)
	}
	if !strings.Contains(m.said(), "rtk: PASS: the session went through headroom and its Bash through rtk") {
		t.Fatalf("output = %q", m.said())
	}
	if !strings.Contains(m.said(), "rtk commands in the session's dir: 3") {
		t.Fatalf("output = %q, want rtk's count as evidence", m.said())
	}
}

func TestVerifyHeadroomRtkFindsRtkThroughMise(t *testing.T) {
	m := verifying(t)
	m.proxied(userRow("JEV-HEADROOM-RTK"))
	m.host.Install("mise", "/usr/bin/mise")
	m.host.Says("mise", fake.Result{Stdout: "/opt/rtk\n"})
	m.host.Says("claude", fake.Result{Stdout: bashStream})

	if code := m.run([]string{"verify", "headroom", "rtk"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2 (rtk's own count could not be read)\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "BLOCKED: rtk's count could not be read") {
		t.Fatalf("output = %q", m.said())
	}
}

func TestVerifyHeadroomIsBlockedWhenMiseKnowsNoRtk(t *testing.T) {
	m := verifying(t)
	m.host.Install("headroom", "/usr/bin/headroom")
	m.host.Install("mise", "/usr/bin/mise")
	m.host.Says("mise", fake.Result{Code: 1})

	if code := m.run([]string{"verify", "headroom", "rtk"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "rtk: BLOCKED: rtk not found") {
		t.Fatalf("output = %q", m.said())
	}
}

func TestVerifyHeadroomReportsEveryTargetAndExitsWithTheWorst(t *testing.T) {
	m := verifying(t)
	m.proxied(`{"tags":{"client":"claude"}}`)
	m.host.Says("jev", fake.Result{Stdout: "OK"})

	// codex fails, rtk is blocked: a failure is the worse of the two.
	if code := m.run([]string{"verify", "headroom", "codex", "rtk"}, strings.NewReader("")); code != 1 {
		t.Fatalf("exit = %d, want 1\n%s", code, m.said())
	}
	if !strings.Contains(m.said(), "codex: FAIL:") || !strings.Contains(m.said(), "rtk: BLOCKED:") {
		t.Fatalf("output = %q, want a line for each target", m.said())
	}
}

func TestVerifyRefusesACommandLineItCannotRun(t *testing.T) {
	for _, argv := range [][]string{
		{"verify"},
		{"verify", "nothing"},
		{"verify", "claude", "extra"},
		{"verify", "pi", "extra"},
		{"verify", "headroom", "nothing"},
	} {
		m := newMachine()
		if code := m.run(argv, strings.NewReader("")); code != 2 {
			t.Fatalf("%v: exit = %d, want 2", argv, code)
		}
		if !strings.Contains(m.err.String(), "usage: jev verify") {
			t.Fatalf("%v: stderr = %q, want the usage", argv, m.err)
		}
	}
}
