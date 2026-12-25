package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/plugins"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

const (
	readList    = "cannot read `claude plugin marketplace list --json` (exit 1: no network)"
	install     = "just claude-plugins-install"
	recordOf    = ".claude/" + plugins.RecordFile
	everything  = "OK   claude-plugins - 2 plugin(s) in 1 Claude home(s)"
	addTools    = "claude plugin marketplace add owner/tools#v1.0.6 --scope user"
	fixedInHome = "OK   claude-plugins - ~/.claude: fixed: "
)

// marketplace is the full path of the checkout's own marketplace.
func (b *bench) marketplace() string {
	return filepath.Join(b.checkout, ".claude-plugin", "marketplace.json")
}

// ready is a bench whose Claude home was brought to the declaration.
func ready(t *testing.T) *bench {
	t.Helper()
	b := newBench(t)
	if exit := b.run("claude"); exit != 0 {
		t.Fatalf("exit %d: %s", exit, b.out.String())
	}
	b.agents.Calls()
	return b
}

func (b *bench) inHome() *fake.ClaudeHome { return b.claude.Homes[filepath.Join(b.home, ".claude")] }

func TestAnEmptyHomeIsFilledOnceAndThenLeftAlone(t *testing.T) {
	b := newBench(t)
	b.want("claude --check", 1,
		"WARN claude-plugins - ~/.claude: marketplace elephant-goldfish-model is missing: "+install,
		"WARN claude-plugins - ~/.claude: marketplace ours is missing: "+install,
		"WARN claude-plugins - ~/.claude: marketplace tools is missing: "+install,
		"WARN claude-plugins - ~/.claude: one@tools is not installed for the user: "+install,
		"WARN claude-plugins - ~/.claude: two@ours is not installed for the user: "+install)
	b.wantCalls()
	if b.get(recordOf) != "" {
		t.Errorf("a check wrote %s", b.get(recordOf))
	}

	b.want("claude", 0,
		fixedInHome+"marketplace elephant-goldfish-model is missing",
		fixedInHome+"marketplace ours is missing",
		fixedInHome+"marketplace tools is missing",
		fixedInHome+"one@tools is not installed for the user",
		fixedInHome+"two@ours is not installed for the user",
		everything)
	b.wantCalls(
		"claude plugin marketplace add google/elephant-goldfish-model#v0.2.0 --scope user",
		"claude plugin marketplace add "+b.marketplace()+" --scope user",
		addTools,
		"claude plugin install one@tools --scope user",
		"claude plugin install two@ours --scope user")
	if got := b.get(recordOf); !strings.Contains(got, `"2026-10-old"`) || !strings.Contains(got, `"one@tools"`) {
		t.Errorf("the record is %s", got)
	}

	b.want("claude", 0, everything)
	b.want("claude --check", 0, everything)
	b.wantCalls()
}

func TestEveryHomeIsVisitedAsItself(t *testing.T) {
	b := newBench(t)
	b.folder(".claude-work")
	b.run("claude")
	for _, call := range b.agents.Calls() {
		if call.Program == "claude" && call.Value("CLAUDE_CONFIG_DIR") != call.Folder {
			t.Errorf("%s ran in %s with the environment %q", call, call.Folder, call.Env)
		}
	}
	for _, folder := range []string{".claude", ".claude-work"} {
		if home := b.claude.Homes[filepath.Join(b.home, folder)]; home == nil || len(home.Plugins) != 2 {
			t.Errorf("%s has %+v", folder, home)
		}
	}
	if len(b.claude.Homes) != 2 {
		t.Errorf("the homes that were touched are %v", b.claude.Homes)
	}
}

func TestAMachineWithoutAClaudeHomeIsNoPass(t *testing.T) {
	b := newBench(t)
	b.home = t.TempDir()
	b.want("claude --check", 0, "INFO claude-plugins - this machine has no Claude home")
	b.want("headroom-mcp --check", 0, "INFO headroom-mcp - this machine has no Claude home")
	b.wantCalls()
}

func TestWithoutClaudeOrJevNothingIsTouched(t *testing.T) {
	b := newBench(t)
	b.agents = fake.NewAgents()
	b.agents.Install("claude", b.claude.Run)
	b.want("claude", 1, "WARN claude-plugins - the EGM release is unknown: this machine has no Jev build; run: just jev-build")
	b.agents = fake.NewAgents()
	b.agents.Install("jev", fake.Says(release))
	b.want("claude", 1, "WARN claude-plugins - claude not on PATH: mise install")
	b.want("headroom-mcp", 1, "WARN headroom-mcp - claude not on PATH: mise install")
	b.wantCalls()
}

func TestADeclarationThatCannotBeReadTouchesNothing(t *testing.T) {
	for _, name := range []string{plugins.Declaration, "dump/harness/agent-homes.json"} {
		b := newBench(t)
		b.file(b.checkout, name, "{")
		if exit := b.run("claude"); exit != 1 || !strings.HasPrefix(b.out.String(), "WARN claude-plugins - cannot read "+name) {
			t.Errorf("exit %d: %s", exit, b.out.String())
		}
		b.wantCalls()
	}
}

func TestAMovedMarketplaceTakesItsPluginsAlong(t *testing.T) {
	b := ready(t)
	b.inHome().Marketplaces["tools"] = "owner/tools#v1.0.5"
	b.want("claude", 0,
		fixedInHome+"marketplace tools is not owner/tools#v1.0.6",
		fixedInHome+"one@tools is not installed for the user", everything)
	b.wantCalls("claude plugin marketplace remove tools --scope user", addTools, "claude plugin install one@tools --scope user")
}

// The remove works and the add does not: the home lost the marketplace and
// its plugins. The next run has to bring both back.
func TestReconcileAddsBackAfterAnInterruptedReplace(t *testing.T) {
	b := ready(t)
	b.inHome().Marketplaces["tools"] = "owner/tools#v1.0.5"
	b.agents.Fail(addTools, "no network")
	b.want("claude", 1, "WARN claude-plugins - ~/.claude: marketplace tools is missing (`"+addTools+"` failed: exit 1: no network)")
	if _, there := b.inHome().Plugins["one@tools"]; there {
		t.Fatal("the plugin survived the loss of its marketplace")
	}
	b.agents.Work(addTools)
	b.want("claude", 0, fixedInHome+"marketplace tools is missing", fixedInHome+"one@tools is not installed for the user", everything)
}

// Without the network every download fails. One thing is lost, and what else
// is old stays as it is.
func TestWithoutTheNetworkOneThingIsLostAtMost(t *testing.T) {
	b := newBench(t)
	b.file(b.checkout, plugins.Declaration, `{
		"marketplaces": {"tools": "owner/tools#v1.0.6", "elephant-goldfish-model": "google/elephant-goldfish-model#v0.2.0"},
		"plugins": ["one@tools", "three@tools", "two@tools"]}`)
	b.claude.Versions["two@tools"], b.claude.Versions["three@tools"] = "1.0.6", "1.0.6"
	b.run("claude")
	b.agents.Calls()
	home := b.inHome()
	for _, plugin := range []string{"one@tools", "two@tools"} {
		home.Plugins[plugin] = fake.ClaudePlugin{Version: "1.0.5", Enabled: true}
		b.agents.Fail("claude plugin install "+plugin+" --scope user", "no network")
	}
	delete(home.Plugins, "three@tools")
	const addEgm = "claude plugin marketplace add google/elephant-goldfish-model#v0.2.0 --scope user"
	home.Marketplaces["elephant-goldfish-model"], home.Marketplaces["tools"] = "google/elephant-goldfish-model#v0.1.0", "owner/tools#v1.0.5"
	b.agents.Fail(addEgm, "no network")
	b.want("claude", 1,
		"WARN claude-plugins - ~/.claude: marketplace elephant-goldfish-model is missing (`"+addEgm+"` failed: exit 1: no network)",
		"WARN claude-plugins - ~/.claude: marketplace tools is not owner/tools#v1.0.6 (left as it is, because the new marketplace elephant-goldfish-model did not come)")
	b.wantCalls("claude plugin marketplace remove elephant-goldfish-model --scope user", addEgm)
	home.Marketplaces["elephant-goldfish-model"], home.Marketplaces["tools"] = "google/elephant-goldfish-model#v0.2.0", "owner/tools#v1.0.6"

	b.want("claude", 1,
		fixedInHome+"three@tools is not installed for the user",
		"WARN claude-plugins - ~/.claude: one@tools is not installed for the user (`claude plugin install one@tools --scope user` failed: exit 1: no network)",
		"WARN claude-plugins - ~/.claude: two@tools is 1.0.5, not 1.0.6 (left as it is, because the new one@tools did not come)")
	b.wantCalls("claude plugin uninstall one@tools --scope user", "claude plugin install one@tools --scope user", "claude plugin install three@tools --scope user")
}

func TestAnInstallThatFailsSaysWhyAndTheOthersGoOn(t *testing.T) {
	b := newBench(t)
	b.agents.Fail("claude plugin install one@tools --scope user", "disk full")
	if exit := b.run("claude"); exit != 1 {
		t.Errorf("exit %d", exit)
	}
	said := b.out.String()
	for _, want := range []string{
		"WARN claude-plugins - ~/.claude: one@tools is not installed for the user (`claude plugin install one@tools --scope user` failed: exit 1: disk full)\n",
		fixedInHome + "two@ours is not installed for the user\n",
	} {
		if !strings.Contains(said, want) {
			t.Errorf("it does not say %q:\n%s", want, said)
		}
	}
	if got := b.get(recordOf); !strings.Contains(got, `"2026-10-old"`) {
		t.Errorf("a migration that is done was not recorded: %s", got)
	}
}

func TestAListThatCannotBeReadIsNeverAnEmptyOne(t *testing.T) {
	b := ready(t)
	b.agents.Fail("claude plugin marketplace list --json", "no network")
	b.want("claude --check", 1, "WARN claude-plugins - ~/.claude: "+readList+": "+install)
	b.want("claude", 1, "WARN claude-plugins - ~/.claude: "+readList)
	b.agents.Work("claude plugin marketplace list --json")
	b.agents.Fail("claude plugin list --json", "no network")
	b.want("claude", 1, "WARN claude-plugins - ~/.claude: cannot read `claude plugin list --json` (exit 1: no network)")
	b.wantCalls()
}

func TestACheckWhoseTimeIsUpEnds(t *testing.T) {
	b := ready(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	b.tool().claude(ctx, plugins.Command{Check: true})
	if said := b.out.String(); !strings.Contains(said, "cannot read `jev pi egm-release --json` (exit 127: no answer in time: context canceled)") {
		t.Errorf("it says %s", said)
	}
}

func TestAPluginTheUserEnablesAgainStaysOnAfterItsMigration(t *testing.T) {
	b := newBench(t)
	b.run("claude")
	home := b.inHome()
	home.Plugins["old@tools"] = fake.ClaudePlugin{Version: "1", Enabled: true}
	home.Plugins["loud@tools"] = fake.ClaudePlugin{Version: "1", Enabled: true}
	b.want("claude", 0, fixedInHome+"loud@tools is declared disabled", everything)
	if !home.Plugins["old@tools"].Enabled || home.Plugins["loud@tools"].Enabled {
		t.Errorf("the plugins are %+v", home.Plugins)
	}
}

func TestARecordNobodyCanReadIsLeftAsItIs(t *testing.T) {
	b := ready(t)
	b.file(b.home, recordOf, "{broken")
	b.inHome().Plugins["old@tools"] = fake.ClaudePlugin{Version: "1", Enabled: true}
	b.want("claude", 1, "WARN claude-plugins - ~/.claude: cannot read claude-plugins.sync-state.json, so no migration runs here and the file stays as it is")
	b.wantCalls()
	if got := b.get(recordOf); got != "{broken" {
		t.Errorf("the record became %q", got)
	}
}

func TestTheSettingsOfAPluginAreReadOnce(t *testing.T) {
	b := newBench(t)
	b.claude.Schemas = map[string]string{"one@tools": `{"token": {"type": "string"}}`}
	const needs = "WARN claude-plugins - ~/.claude: one@tools has options without a default (token); it may need per-home settings, so it stays out of the shared set (ADR 0057)"
	if exit := b.run("claude"); exit != 1 || !strings.HasSuffix(b.out.String(), needs+"\n") {
		t.Errorf("exit %d: %s", exit, b.out.String())
	}
	b.agents.Calls()
	b.want("claude", 1, needs)
	for _, call := range b.agents.Calls() {
		if strings.Contains(call.String(), "configure") {
			t.Errorf("it asked again: %s", call)
		}
	}
}

func TestOnlyEgmIsTouchedWhenAskedFor(t *testing.T) {
	b := newBench(t)
	b.file(b.checkout, plugins.Declaration, `{
		"marketplaces": {"tools": "owner/tools", "egm": "google/egm#v0.1.0"}, "plugins": ["one@tools", "egm@egm"]}`)
	b.file(b.claude.Copies, "egm/.claude-plugin/marketplace.json", `{"plugins": [{"name": "egm"}]}`)
	b.claude.Versions["egm@egm"] = "0.3.0"
	b.agents.Install("jev", fake.Says(strings.NewReplacer("v0.2.0", "v0.3.0", "pinned", "deploy").Replace(release)))
	b.want("claude --egm-only", 0, fixedInHome+"marketplace egm is missing", fixedInHome+"egm@egm is not installed for the user",
		"OK   claude-plugins - 1 plugin(s) in 1 Claude home(s)")
	b.wantCalls("claude plugin marketplace add google/egm#v0.3.0 --scope user", "claude plugin install egm@egm --scope user")
}

func TestALanguageServerThatDoesNotStartIsNamedOnce(t *testing.T) {
	b := newBench(t)
	b.folder(".claude-work")
	b.file(b.claude.Copies, "tools/.claude-plugin/marketplace.json", "{broken")
	b.file(b.checkout, ".claude-plugin/marketplace.json", `{"plugins": [{"name": "two", "lspServers": {"go": {"command": "gopls"}, "rust": {"command": "rust-analyzer"}}}]}`)
	b.agents.Install("gopls", func(call fake.AgentCall) port.Output {
		if call.String() == "gopls version" {
			return port.Output{Stdout: "v1"}
		}
		return port.Output{ExitCode: 2, Stderr: "unknown flag"}
	})
	b.agents.Install("rust-analyzer", func(fake.AgentCall) port.Output { return port.Output{ExitCode: 1, Stderr: "no component"} })
	b.run("claude")
	b.want("claude --check", 1,
		"WARN claude-plugins - cannot read the manifest of the marketplace tools",
		"WARN claude-plugins - two@ours needs `rust-analyzer` for its LSP server, but it does not answer `rust-analyzer --version` (exit 1: no component); provide it with mise (config/mise/config.toml)")
}
