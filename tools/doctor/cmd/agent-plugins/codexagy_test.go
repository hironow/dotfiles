package main

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// codex is Codex with its marketplaces in memory. Only EGM's has a checkout.
type codex struct {
	marketplace string // the ref of EGM's, or none
	plugins     map[string]string
}

func (c *codex) run(call fake.AgentCall) port.Output {
	words := strings.TrimPrefix(strings.TrimSuffix(call.String(), " --json"), "codex plugin ")
	switch {
	case words == "marketplace list" && c.marketplace == "":
		return port.Output{Stdout: `{"marketplaces": [{"name": "other", "root": "/o"}]}`}
	case words == "marketplace list":
		return port.Output{Stdout: `{"marketplaces": [{"name": "egm", "root": "/egm"}]}`}
	case strings.HasPrefix(words, "list --json -m "):
		var installed []string
		for plugin, version := range c.plugins {
			if strings.HasSuffix(plugin, "@"+strings.TrimPrefix(words, "list --json -m ")) {
				installed = append(installed, fmt.Sprintf(`{"pluginId": %q, "version": %q, "enabled": true}`, plugin, version))
			}
		}
		return port.Output{Stdout: `{"installed": [` + strings.Join(installed, ", ") + `]}`}
	case strings.HasPrefix(words, "marketplace add "):
		c.marketplace = words[strings.LastIndex(words, " ")+1:]
	case words == "marketplace remove egm":
		c.marketplace = ""
	case words == "add egm@egm":
		c.plugins["egm@egm"] = strings.TrimPrefix(c.marketplace, "v")
	case strings.HasPrefix(words, "remove "):
		delete(c.plugins, strings.TrimPrefix(words, "remove "))
	default:
		return port.Output{ExitCode: 2, Stderr: "unknown command " + words}
	}
	return port.Output{}
}

// git knows the commit of the release's tag, and of any other ref nothing
// but that it is another.
func (c *codex) git(fake.AgentCall) port.Output {
	if c.marketplace == "v0.2.0" {
		return port.Output{Stdout: "abc\n"}
	}
	return port.Output{Stdout: "def\n"}
}

// antigravity holds one EGM.
type antigravity struct{ listed string }

func (a *antigravity) run(call fake.AgentCall) port.Output {
	switch {
	case strings.HasSuffix(call.String(), " plugin list --json"):
		return port.Output{Stdout: a.listed}
	case strings.Contains(call.String(), " plugin install "), strings.HasSuffix(call.String(), " plugin enable egm"):
		a.listed = `[{"name": "egm", "version": "0.2.0", "enabled": true}]`
	}
	return port.Output{}
}

func (b *bench) withCodexAndAntigravity(name string) (*codex, *antigravity) {
	c, a := &codex{plugins: map[string]string{}}, &antigravity{listed: "[]"}
	b.agents.Install("codex", c.run)
	b.agents.Install("git", c.git)
	b.agents.Install(name, a.run)
	return c, a
}

func TestCodexAndAntigravityGetTheReleaseOfPi(t *testing.T) {
	b := newBench(t)
	c, _ := b.withCodexAndAntigravity("agy")
	c.marketplace = "v0.1.0"
	c.plugins["warp@codex-warp"] = "1"
	bundle := filepath.Join(b.home, ".pi", "agent", "git", "egm")
	const recipe = "just codex-agy-plugins-install"
	b.want("codex-agy --check", 1,
		"WARN codex-agy-plugins - codex's EGM marketplace is not at v0.2.0: "+recipe,
		"WARN codex-agy-plugins - codex keeps warp@codex-warp, whose hooks open a window on Windows: "+recipe,
		"WARN codex-agy-plugins - agy has no EGM: "+recipe)
	b.wantCalls()
	b.want("codex-agy", 0,
		"OK   codex-agy-plugins - fixed: codex's EGM marketplace is not at v0.2.0",
		"OK   codex-agy-plugins - fixed: codex keeps warp@codex-warp, whose hooks open a window on Windows",
		"OK   codex-agy-plugins - fixed: agy has no EGM",
		"OK   codex-agy-plugins - EGM v0.2.0 in 2 agent(s)")
	b.wantCalls(
		"codex plugin marketplace remove egm --json",
		"codex plugin marketplace add google/elephant-goldfish-model --ref v0.2.0 --json",
		"codex plugin add egm@egm --json",
		"codex plugin remove warp@codex-warp",
		"jev pi verify-egm "+bundle,
		"agy plugin install "+bundle)
	b.want("codex-agy --check", 0, "OK   codex-agy-plugins - EGM v0.2.0 in 2 agent(s)")
	b.wantCalls()
}

func TestAMarketplaceThatWasOnlyRemovedIsNoFix(t *testing.T) {
	b := newBench(t)
	c, a := b.withCodexAndAntigravity("agy")
	c.marketplace, a.listed = "v0.1.0", `[{"name": "egm", "version": "0.2.0", "enabled": true}]`
	add := "codex plugin marketplace add google/elephant-goldfish-model --ref v0.2.0 --json"
	b.agents.Fail(add, "no network")
	b.want("codex-agy", 1, "WARN codex-agy-plugins - codex has no EGM marketplace (`"+add+"` failed: exit 1: no network)")
}

func TestABundleJevDoesNotApproveIsNotInstalled(t *testing.T) {
	b := newBench(t)
	b.env = []string{"PI_CODING_AGENT_DIR=" + filepath.Join(b.home, "pi")}
	c, _ := b.withCodexAndAntigravity("antigravity")
	c.marketplace, c.plugins["egm@egm"] = "v0.2.0", "0.2.0"
	verify := "jev pi verify-egm " + filepath.Join(b.home, "pi", "git", "egm")
	b.agents.Fail(verify, "EGM lacks a skill")
	b.want("codex-agy", 1, "WARN codex-agy-plugins - antigravity has no EGM (`"+verify+"` failed: exit 1: EGM lacks a skill)")
	b.wantCalls(verify)
}

func TestAMachineWithoutCodexOrAntigravityIsSkipped(t *testing.T) {
	b := newBench(t)
	b.want("codex-agy", 0,
		"INFO codex-agy-plugins - codex not on PATH; skipped",
		"INFO codex-agy-plugins - antigravity / agy not on PATH; skipped",
		"INFO codex-agy-plugins - neither Codex nor Antigravity is here")
	b.agents.Fail("jev pi egm-release --json", "damaged")
	b.want("codex-agy --check", 1, "WARN codex-agy-plugins - cannot read `jev pi egm-release --json` (exit 1: damaged)")
}

func TestACodexThatDoesNotAnswerIsLeftAlone(t *testing.T) {
	for _, silent := range []string{"codex plugin marketplace list --json", "git -C /egm rev-parse HEAD", "codex plugin list --json -m codex-warp"} {
		b := newBench(t)
		c, a := b.withCodexAndAntigravity("agy")
		c.marketplace, a.listed = "v0.1.0", `[{"name": "egm", "version": "0.2.0", "enabled": true}]`
		b.agents.Fail(silent, "no network")
		if exit := b.run("codex-agy"); exit != 1 || !strings.HasPrefix(b.out.String(), "WARN codex-agy-plugins - cannot read `"+silent+"`") {
			t.Errorf("exit %d: %s", exit, b.out.String())
		}
		b.wantCalls()
	}
}
