package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

const registerHeadroom = "claude mcp add headroom --scope user --env DO_NOT_TRACK=1 --env HEADROOM_BEACON=off -- mise x -- headroom mcp serve"

func TestHeadroomIsRegisteredInEveryClaudeHome(t *testing.T) {
	b := newBench(t)
	b.folder(".claude-work")
	b.file(b.home, ".claude-work/.claude.json", `{"mcpServers": {"headroom": {"command": "headroom"}}}`)
	b.want("headroom-mcp --check", 1,
		"WARN headroom-mcp - ~/.claude: no headroom MCP server: just headroom-mcp-register",
		"WARN headroom-mcp - ~/.claude-work: headroom runs headroom: just headroom-mcp-register")
	b.wantCalls()
	b.want("headroom-mcp", 0,
		"OK   headroom-mcp - ~/.claude: fixed: no headroom MCP server",
		"OK   headroom-mcp - ~/.claude-work: fixed: headroom runs headroom",
		"OK   headroom-mcp - headroom registered, egress off, in 2 Claude home(s)")
	b.wantCalls(registerHeadroom, "claude mcp remove headroom --scope user", registerHeadroom)
	b.want("headroom-mcp --check", 0, "OK   headroom-mcp - headroom registered, egress off, in 2 Claude home(s)")
}

func TestARegistrationThatDidNotTakeIsNoFix(t *testing.T) {
	b := newBench(t)
	b.agents.Install("claude", func(fake.AgentCall) port.Output { return port.Output{} })
	b.want("headroom-mcp", 1, "WARN headroom-mcp - ~/.claude: no headroom MCP server")
	b.agents.Install("claude", func(fake.AgentCall) port.Output { return port.Output{ExitCode: 1, Stderr: "read-only"} })
	b.want("headroom-mcp", 1, "WARN headroom-mcp - ~/.claude: no headroom MCP server (`"+registerHeadroom+"` failed: exit 1: read-only)")
	b.agents.Calls()
	b.file(b.home, ".claude/.claude.json", "{broken")
	b.want("headroom-mcp", 1, "WARN headroom-mcp - ~/.claude: could not read the MCP registry")
	b.wantCalls()
}

func TestARegistrationThatWasOnlyRemovedIsNoFix(t *testing.T) {
	b := newBench(t)
	b.file(b.home, ".claude/.claude.json", `{"mcpServers": {
		"headroom": {"command": "headroom"}, "docs": {"url": "https://old.example"}, "private": {"url": "https://old.example"}}}`)
	b.agents.Fail(registerHeadroom, "disk full")
	b.want("headroom-mcp", 1, "WARN headroom-mcp - ~/.claude: no headroom MCP server (`"+registerHeadroom+"` failed: exit 1: disk full)")
	addDocs := "claude mcp add --scope user --transport http docs https://docs.example/mcp"
	b.agents.Fail(addDocs, "disk full")
	if exit := b.run("mcp"); exit != 1 || strings.Contains(b.out.String(), "fixed: ") ||
		!strings.Contains(b.out.String(), "WARN agent-mcp - claude ~/.claude: docs is missing (`"+addDocs+"` failed: exit 1: disk full)\n"+
			"WARN agent-mcp - claude ~/.claude: private is at another URL (left as it is, because the new docs did not come)\n") {
		t.Errorf("exit %d: %s", exit, b.out.String())
	}
}

// The settings of the folder in which it runs count for `claude`.
func TestClaudeRunsInTheHomeWhoseRegistryItChanges(t *testing.T) {
	b := newBench(t)
	b.file(b.home, ".claude.json", "{}")
	b.run("headroom-mcp")
	b.run("mcp")
	homes := map[string]int{}
	for _, call := range b.agents.Calls() {
		if call.Program != "claude" {
			continue
		}
		want := call.Value("CLAUDE_CONFIG_DIR")
		if want == "" {
			want = b.home // a plain `claude`
		}
		if homes[want]++; call.Folder != want {
			t.Errorf("%s ran in %s, want %s", call, call.Folder, want)
		}
	}
	if len(homes) != 2 {
		t.Errorf("claude was asked for %v", homes)
	}
}

// codexRegistry is `codex mcp add`, which writes TOML.
func codexRegistry(file string) func(fake.AgentCall) port.Output {
	return func(call fake.AgentCall) port.Output {
		text, _ := os.ReadFile(file)
		if err := os.WriteFile(file, append(text, "[mcp_servers."+call.Args[2]+"]\nurl = \""+call.Args[4]+"\"\n"...), 0o600); err != nil {
			return port.Output{ExitCode: 1, Stderr: err.Error()}
		}
		return port.Output{}
	}
}

func TestEveryAgentGetsTheDeclaredServers(t *testing.T) {
	b := newBench(t)
	b.file(b.home, ".claude.json", `{"mcpServers": {"mine": {"url": "https://mine.example"}}}`)
	for _, folder := range []string{"elsewhere", ".pi/agent", ".gemini/config"} {
		b.folder(folder)
	}
	b.env = []string{"CODEX_HOME=" + filepath.Join(b.home, "elsewhere"), "CLAUDE_CONFIG_DIR=" + filepath.Join(b.home, ".claude")}
	b.agents.Install("codex", codexRegistry(filepath.Join(b.home, "elsewhere", "config.toml")))
	b.agents.Install("pi", fake.Registry(filepath.Join(b.home, ".pi", "agent", "mcp.json")))
	b.agents.Install("agy", fake.Registry(filepath.Join(b.home, ".gemini", "config", "mcp_config.json")))

	if exit := b.run("mcp --check"); exit != 1 {
		t.Errorf("exit %d: %s", exit, b.out.String())
	}
	b.wantCalls()
	if exit := b.run("mcp"); exit != 0 {
		t.Errorf("exit %d", exit)
	}
	said := b.out.String()
	for _, want := range []string{
		"OK   agent-mcp - claude ~: fixed: docs is missing\n",
		"OK   agent-mcp - claude ~/.claude: fixed: private is missing\n",
		"OK   agent-mcp - codex: fixed: docs is missing\n",
		"OK   agent-mcp - pi: fixed: private is missing\n",
		"INFO agent-mcp - private: sign in once: pi mcp login private\n",
		"OK   agent-mcp - antigravity: fixed: docs is missing\n",
		"INFO agent-mcp - private for codex: codex mcp add private --url https://private.example/mcp (it signs in through the browser)\n",
		"INFO agent-mcp - keyed for claude ~/.claude: CLAUDE_CONFIG_DIR=~/.claude claude mcp add ",
		"OK   agent-mcp - declared MCP servers registered in 5 place(s)\n",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("it does not say %q:\n%s", want, said)
		}
	}
	if got := b.get(".claude.json"); !strings.Contains(got, "https://mine.example") || !strings.Contains(got, "https://docs.example") {
		t.Errorf("the registry of a plain claude is %s", got)
	}
	b.agents.Calls()
	if exit := b.run("mcp --check"); exit != 0 {
		t.Errorf("a second look: exit %d: %s", exit, b.out.String())
	}
	b.wantCalls()
}

func TestAPlainClaudeIsVisitedOnlyOnceItKeepsARegistry(t *testing.T) {
	b := newBench(t)
	b.run("mcp")
	if b.get(".claude.json") != "" {
		t.Errorf("a registry was made for a plain claude: %s", b.get(".claude.json"))
	}
	if said := b.out.String(); !strings.HasPrefix(said, "INFO agent-mcp - codex not on PATH; skipped\nINFO agent-mcp - pi not on PATH; skipped\nINFO agent-mcp - antigravity / agy not on PATH; skipped\n") ||
		!strings.HasSuffix(said, "OK   agent-mcp - declared MCP servers registered in 1 place(s)\n") {
		t.Errorf("it says %s", said)
	}
}

func TestARegistryNobodyCanReadIsLeftAlone(t *testing.T) {
	b := newBench(t)
	b.file(b.home, ".claude/.claude.json", "{broken")
	if exit := b.run("mcp"); exit != 1 || !strings.Contains(b.out.String(), "WARN agent-mcp - claude ~/.claude: could not read the MCP registry\n") {
		t.Errorf("exit %d: %s", exit, b.out.String())
	}
	b.wantCalls()
	b.agents = fake.NewAgents()
	if exit := b.run("mcp"); exit != 0 || !strings.HasSuffix(b.out.String(), "INFO agent-mcp - this machine has no agent\n") {
		t.Errorf("exit %d: %s", exit, b.out.String())
	}
}

func TestADeclarationOfServersNobodyCanReadTouchesNothing(t *testing.T) {
	b := newBench(t)
	b.file(b.checkout, "dump/harness/mcp-servers.json", `{"servers": {"docs": {"url": "https://d", "singin": true}}}`)
	if exit := b.run("mcp"); exit != 1 || !strings.HasPrefix(b.out.String(), "WARN agent-mcp - cannot read dump/harness/mcp-servers.json") {
		t.Errorf("exit %d: %s", exit, b.out.String())
	}
	b.wantCalls()
}
