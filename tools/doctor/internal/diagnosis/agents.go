package diagnosis

import (
	"path"
	"slices"

	"github.com/hironow/dotfiles/tools/doctor/internal/aitools"
	"github.com/hironow/dotfiles/tools/doctor/internal/codexhooks"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// The command line tools of the agents whose setup has checkers of its own.
const (
	codexCli  = "codex"
	claudeCli = "claude"
)

// AgentClis are the command line tools to look for on PATH.
func AgentClis() []string { return []string{codexCli, claudeCli} }

// AiTooling is what the shell read for the check ai-tools.
type AiTooling struct {
	Tools aitools.Facts
	// OnPath are those of AgentClis that this machine has, and Checked what
	// their AgentCheckers said.
	OnPath     []string
	Checked    []Checked
	CodexHooks codexhooks.Facts
}

// AgentCheckers are those of the agents on PATH, at the checkout at root.
func AgentCheckers(host machine.Host, root string, onPath []string) []Checker {
	var checkers []Checker
	if slices.Contains(onPath, codexCli) {
		checkers = append(checkers, codexCheckers(host, root)...)
	}
	if slices.Contains(onPath, claudeCli) {
		checkers = append(checkers, claudeCheckers(host, root)...)
	}
	return checkers
}

func codexCheckers(host machine.Host, root string) []Checker {
	files := []string{"codex_hooks_trust.py"}
	if host.OS == machine.Windows {
		// Only there Codex runs its sandbox as another user.
		files = append(files, "codex_sandbox_tools.py")
	}
	var checkers []Checker
	for _, file := range files {
		checker := script(root, file, file, "--check")
		checker.missing = "uv missing: cannot run its --check"
		checker.violationExit = 1
		checkers = append(checkers, checker)
	}
	return checkers
}

func claudeCheckers(host machine.Host, root string) []Checker {
	program := path.Join(root, "output/doctor/agent-plugins")
	if host.OS == machine.Windows {
		program += ".exe"
	}
	var checkers []Checker
	for _, command := range []string{"claude", "headroom-mcp"} {
		checkers = append(checkers, Checker{
			Program: program, Args: []string{command, "--check", "--root", root},
			name: "agent-plugins", missing: "not built, so " + command + " is unchecked -- run: just doctor-build",
			violationExit: 1,
		})
	}
	return checkers
}

// AiToolLines are the lines of the check ai-tools: the tools, then the setup of
// each agent.
func AiToolLines(read AiTooling) []machine.Finding {
	findings := aitools.Report(read.Tools)
	for _, checked := range read.Checked {
		findings = append(findings, checked.findings()...)
	}
	if slices.Contains(read.OnPath, codexCli) {
		findings = append(findings, codexhooks.Report(read.Tools.Host, read.CodexHooks)...)
	}
	for _, agent := range []struct{ cli, check string }{{codexCli, "codex-hooks"}, {claudeCli, "claude-plugins"}} {
		if !slices.Contains(read.OnPath, agent.cli) {
			findings = append(findings, machine.Finding{Line: report.Line{
				Level: report.Info, Name: agent.check, Detail: agent.cli + " not on PATH; skipped",
			}})
		}
	}
	return findings
}
