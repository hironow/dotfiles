package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/guards"
	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

const (
	claudeLink = "/home/x/.local/share/dotfiles/agent-hooks/current/claude/agent-hook"
	codexLink  = "/home/x/.local/share/dotfiles/agent-hooks/current/codex/agent-hook"
)

// guarded is a machine with one Claude home and one Codex home, each with
// the guard of commands.
func guarded(codexFolder string) *rig {
	r := newRig(map[string]string{
		"/checkout/" + homes.Declaration: `{"homes":[
			{"key":"claude","folder":".claude","kind":"claude","skills":true},
			{"key":"work-a","folder":".claude-work-a","kind":"claude","skills":true}]}`,
		"/home/x/.claude/settings.json": `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command",
			"command":"` + claudeLink + `","args":["claude","pre","--hook","command-guard"]}]}]}}`,
		codexFolder + "/hooks.json": `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command",
			"command":"'` + codexLink + `' codex pre --hook command-guard || { printf '%s\\n' 'agent-hook failed' >&2; exit 2; }"}]}]}}`,
	})
	r.root = "/checkout"
	r.environ = []string{"SHELL=/bin/zsh"}
	return r
}

// blocksPip answers as the guard of commands does.
func blocksPip(call fake.HookCall) port.Output {
	if strings.Contains(string(call.Input), "pip --version") {
		return port.Output{ExitCode: 2, Stderr: "BLOCKED: use uv"}
	}
	return port.Output{}
}

func TestDoctorStartsTheGuardsOfEveryHomeAndLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	for name, folder := range map[string]string{"the usual place": "/home/x/.codex", "CODEX_HOME": "/elsewhere"} {
		r := guarded(folder)
		if name == "CODEX_HOME" {
			r.environ = append(r.environ, "CODEX_HOME=/elsewhere")
		}
		r.hooks.Install(claudeLink, blocksPip)
		r.hooks.Install("/bin/zsh", blocksPip)
		wants(t, linesOf(r.doctor), guards.Name, report.OK, "2 guard(s) in 2 agent home(s)")
		if left := r.hooks.Folders(); left != 0 {
			t.Errorf("%s: %d scratch folder(s) are left", name, left)
		}
	}
}

func TestDoctorFindsAGuardThatDoesNotWork(t *testing.T) {
	t.Parallel()
	r := guarded("/home/x/.codex")
	r.hooks.Install("/bin/zsh", blocksPip)
	lines := linesOf(r.doctor)[guards.Name]
	if len(lines) != 2 {
		t.Fatalf("lines = %v, want one for each question of the guard that cannot start", lines)
	}
	for _, line := range lines {
		if line.Level != report.Err || !strings.Contains(line.Detail, "~/.claude") || !strings.Contains(line.Detail, "no such file") {
			t.Errorf("%v, want an ERR that names the home and the reason", line)
		}
	}
}

func TestCodexOnWindowsStartsItsGuardsWithPowerShell(t *testing.T) {
	t.Parallel()
	for _, shell := range []string{"pwsh", "powershell"} {
		r := guarded("/home/x/.codex")
		r.host.OS = machine.Windows
		r.files.Put("/home/x/.claude/settings.json", "{}")
		r.files.Put("/home/x/.codex/hooks.json", `{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command",
			"command":"& '`+codexLink+`.exe' codex pre --hook command-guard; if ($LASTEXITCODE -ne 0) { '{\"hookSpecificOutput\":{\"hookEventName\":\"PreToolUse\",\"permissionDecision\":\"deny\",\"permissionDecisionReason\":\"agent-hook failed\"}}' }"}]}]}}`)
		r.commands.Install(shell, fake.Reply{})
		r.hooks.Install("/fake/bin/"+shell, blocksPip)
		wants(t, linesOf(r.doctor), guards.Name, report.OK, "1 guard(s) in 1 agent home(s)")
	}
}

func TestWithoutAFolderForTheQuestionsTheGuardsAreNotChecked(t *testing.T) {
	t.Parallel()
	r := guarded("/home/x/.codex")
	r.hooks.Full = errors.New("no space left")
	wants(t, linesOf(r.doctor), guards.Name, report.Err, "no space left")
}

func TestAHomeWhoseHooksCannotBeReadIsNamed(t *testing.T) {
	t.Parallel()
	r := guarded("/home/x/.codex")
	r.files.Put("/checkout/"+homes.Declaration, "{")
	r.hooks.Install("/bin/zsh", blocksPip)
	wants(t, linesOf(r.doctor), guards.Name, report.Warn, homes.Declaration)
}
