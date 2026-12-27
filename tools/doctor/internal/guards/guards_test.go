package guards

import (
	"fmt"
	"strings"
	"testing"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

const (
	unixLink    = "/state/dotfiles/agent-hooks/current/claude/agent-hook"
	windowsLink = `C:\state\dotfiles\agent-hooks\current\codex\agent-hook.exe`

	shTail = ` || { printf '%s\n' 'agent-hook failed' >&2; exit 2; }`
	psTail = `; if ($LASTEXITCODE -ne 0) { '{"hookSpecificOutput":{"hookEventName":"PreToolUse",` +
		`"permissionDecision":"deny","permissionDecisionReason":"agent-hook failed"}}' }`
)

func posix() Shell { return Shell{Program: "/bin/sh"} }

func powerShell() Shell { return Shell{Program: "pwsh", PowerShell: true} }

// registration is a file with these handlers before a tool runs, each beside
// the tools of its guard.
func registration(t *testing.T, handlers ...map[string]any) []byte {
	t.Helper()
	var groups []any
	for _, handler := range handlers {
		tools := "Write|Edit|NotebookEdit"
		if strings.Contains(fmt.Sprint(handler), "command-guard") {
			tools = "Bash"
		}
		groups = append(groups, map[string]any{"matcher": tools, "hooks": []any{handler}})
	}
	text, err := json.Marshal(map[string]any{"hooks": map[string]any{"PreToolUse": groups}})
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func claudeHandler(program string, args ...string) map[string]any {
	return map[string]any{"type": "command", "command": program, "args": args}
}

func codexHandler(command string) map[string]any {
	return map[string]any{"type": "command", "command": command}
}

func claudeHome(t *testing.T, handlers ...map[string]any) Home {
	t.Helper()
	return Home{Name: "~/.claude", Kind: homes.Claude, Registration: registration(t, handlers...)}
}

func codexHome(t *testing.T, handlers ...map[string]any) Home {
	t.Helper()
	return Home{Name: "~/.codex", Kind: homes.Codex, Registration: registration(t, handlers...)}
}

func TestAHookThatIsNoGuardOfAgentHookIsNotThisChecksMatter(t *testing.T) {
	t.Parallel()
	plan := Read([]Home{
		claudeHome(
			t, claudeHandler(unixLink, "claude", "pre", "--hook", "rtk"), codexHandler("~/.claude/hooks/block-secrets.sh"),
			map[string]any{"type": "command", "command": "x", "args": "one word"}, map[string]any{"type": "prompt"},
			claudeHandler("/opt/other", "--hook", "files-guard"),
		),
		{Name: "~/.claude-work-a", Kind: homes.Claude, Registration: []byte(`{}`)},
		{Name: "~/.claude-work-b", Kind: homes.Claude},
	}, posix())
	if len(plan.Guards) != 0 || len(plan.Problems) != 0 {
		t.Errorf("guards = %v, problems = %q; want none", plan.Guards, plan.Problems)
	}
}

func TestARegistrationThatCannotBeReadIsNamed(t *testing.T) {
	t.Parallel()
	for name, home := range map[string]Home{
		"no JSON":      {Name: "~/.codex", Kind: homes.Codex, Registration: []byte(`{`)},
		"not readable": {Name: "~/.codex", Kind: homes.Codex, Problem: "permission denied"},
	} {
		plan := Read([]Home{home}, posix())
		if len(plan.Guards) != 0 || len(plan.Problems) != 1 || !strings.Contains(plan.Problems[0], "~/.codex") {
			t.Errorf("%s: guards = %v, problems = %q; want one problem that names the home", name, plan.Guards, plan.Problems)
		}
	}
}

func TestALineRunsOnlyInTheShellThatItIsWrittenFor(t *testing.T) {
	t.Parallel()
	sh := "'" + unixLink + "' codex pre --hook files-guard" + shTail
	ps := "& '" + windowsLink + "' codex pre --hook files-guard" + psTail
	for name, c := range map[string]struct {
		command string
		shell   Shell
		want    string
	}{
		"sh in sh":                 {sh, posix(), ""},
		"PowerShell in PowerShell": {ps, powerShell(), ""},
		"sh in PowerShell":         {sh, powerShell(), "form"},
		"PowerShell in sh":         {ps, posix(), "form"},
		"sh in none":               {sh, Shell{}, "no shell"},
		"PowerShell in none":       {ps, Shell{PowerShell: true}, "no shell"},
	} {
		plan := Read([]Home{codexHome(t, codexHandler(c.command))}, c.shell)
		if len(plan.Guards)+len(plan.Problems) != 1 || !strings.Contains(strings.Join(plan.Problems, ""), c.want) || (c.want == "") != (len(plan.Guards) == 1) {
			t.Errorf("%s: guards = %v, problems = %q; want %q", name, plan.Guards, plan.Problems, c.want)
		}
	}
}

func TestCodexRunsAHookInThePersonsOwnShellAndOnWindowsInPowerShell(t *testing.T) {
	t.Parallel()
	for own, want := range map[string]string{
		"/usr/bin/zsh": "/usr/bin/zsh", "/bin/bash": "/bin/bash", "/usr/bin/fish": "/bin/sh", "": "/bin/sh",
	} {
		if got := CodexShell(machine.Host{OS: machine.Linux}, own, "/bin/sh", "pwsh"); got != (Shell{Program: want}) {
			t.Errorf("CodexShell(%q) = %+v, want %q", own, got, want)
		}
		if got := CodexShell(machine.Host{OS: machine.Windows}, own, "/bin/sh", "pwsh"); got != powerShell() {
			t.Errorf("CodexShell(%q) on Windows = %+v, want PowerShell", own, got)
		}
	}
}
