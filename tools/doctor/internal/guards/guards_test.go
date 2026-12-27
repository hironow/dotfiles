package guards

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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

// rendered are the registrations that agent-hook's own renderer writes, by
// the name of the case.
func rendered(t *testing.T) map[string][]byte {
	t.Helper()
	file, err := os.Open(filepath.FromSlash("../../../agent-hooks/internal/rendercorpus/render.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	found := map[string][]byte{}
	lines := bufio.NewScanner(file)
	lines.Buffer(nil, 1<<20)
	for lines.Scan() {
		var record struct {
			Case   string `json:"case"`
			Stdout string `json:"stdout"`
		}
		if err := json.Unmarshal(lines.Bytes(), &record); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(record.Case, "render/") {
			found[record.Case] = []byte(record.Stdout)
		}
	}
	if err := lines.Err(); err != nil || len(found) == 0 {
		t.Fatalf("no rendered registration: %v", err)
	}
	return found
}

func TestEveryFormThatTheRendererWritesIsStartedAsItsAgentStartsIt(t *testing.T) {
	t.Parallel()
	taken := map[string]int{}
	for name, text := range rendered(t) {
		words := strings.Split(name, "/")
		harness, system, shell := words[1], words[2], words[3]
		runs := posix()
		if system == "windows" {
			runs = powerShell()
		}
		plan := Read([]Home{{Name: "~/.home", Kind: harness, Registration: text}}, runs)
		if shell == "cmd" {
			if len(plan.Guards) != 0 || len(plan.Problems) != 3 {
				t.Errorf("%s: guards = %v, problems = %v; want nothing started and three problems", name, plan.Guards, plan.Problems)
			}
			continue
		}
		var names []string
		for _, guard := range plan.Guards {
			names = append(names, guard.Name)
			program, first := guard.Program, guard.Args[0]
			switch {
			case harness == homes.Claude && (first != "claude" || !strings.Contains(program, "agent-hook")),
				harness == homes.Codex && system == "windows" && (program != "pwsh" || first != "-NoProfile"),
				harness == homes.Codex && system != "windows" && (program != "/bin/sh" || first != "-c"):
				t.Errorf("%s: %s starts %q %q", name, guard.Name, program, guard.Args)
			}
		}
		slices.Sort(names)
		if want := []string{"command-guard", "files-guard", "secrets-guard"}; !slices.Equal(names, want) || len(plan.Problems) != 0 {
			t.Errorf("%s: guards = %q, problems = %v; want %q and none", name, names, plan.Problems, want)
		}
		taken[harness+"/"+system]++
	}
	for _, form := range []string{"claude/darwin", "claude/linux", "claude/windows", "codex/darwin", "codex/linux", "codex/windows"} {
		if taken[form] == 0 {
			t.Errorf("the corpus has no %s, so this test shows nothing about it", form)
		}
	}
}

func TestWhatIsNotAKnownFormIsNeverStarted(t *testing.T) {
	t.Parallel()
	sh := func(program, tail string) Home {
		return codexHome(t, codexHandler(program+" codex pre --hook files-guard"+tail))
	}
	for name, home := range map[string]Home{
		"another program first":     codexHome(t, codexHandler("rm -rf x; '"+unixLink+"' codex pre --hook files-guard"+shTail)),
		"more after the tail":       sh("'"+unixLink+"'", shTail+"; rm -rf x"),
		"no tail":                   sh("'"+unixLink+"'", ""),
		"a tail of another shell":   sh("'"+unixLink+"'", psTail),
		"a quote ends early in sh":  sh("'/x'; rm -rf x; '"+unixLink+"'", shTail),
		"a quote ends early in ps":  sh("& 'C:/x'; rm x; & '"+windowsLink+"'", psTail),
		"a curly quote ends in ps":  sh("& 'C:/x’; rm x; ‘"+windowsLink+"'", psTail),
		"a wildcard in ps":          sh(`& 'C:\*\dotfiles\agent-hooks\current\codex\agent-hook.exe'`, psTail),
		"no opening quote":          sh(unixLink+"'", shTail),
		"no closing quote":          sh("'"+unixLink, shTail),
		"another program's name":    sh("'/state/dotfiles/agent-hooks/current/codex/agent-hook2'", shTail),
		"another folder":            sh("'/tmp/agent-hook'", shTail),
		"a release, not the link":   sh("'/state/dotfiles/agent-hooks/releases/0123456789abcdef/agent-hook'", shTail),
		"claude, another folder":    claudeHome(t, claudeHandler("/tmp/agent-hook", "claude", "pre", "--hook", "files-guard")),
		"claude, one word more":     claudeHome(t, claudeHandler(unixLink, "claude", "pre", "--hook", "files-guard", "--x")),
		"claude, another harness":   claudeHome(t, claudeHandler(unixLink, "codex", "pre", "--hook", "files-guard")),
		"claude, one line of shell": claudeHome(t, codexHandler(unixLink+" claude pre --hook files-guard")),
	} {
		for _, shell := range []Shell{posix(), powerShell()} {
			plan := Read([]Home{home}, shell)
			if len(plan.Guards) != 0 || len(plan.Problems) != 1 || !strings.Contains(plan.Problems[0], "files-guard") {
				t.Errorf("%s: guards = %v, problems = %q; want one problem that names the guard", name, plan.Guards, plan.Problems)
			}
		}
	}
}

func TestAGuardThatItsAgentWouldNotStartIsNotStarted(t *testing.T) {
	t.Parallel()
	link := `"command":"` + unixLink + `","args":["claude","pre","--hook","command-guard"]`
	for name, c := range map[string]struct{ group, want string }{
		"for other tools": {`"matcher":"Write","hooks":[{"type":"command",` + link + `}]`, `"Write"`},
		"for no tool":     {`"hooks":[{"type":"command",` + link + `}]`, `""`},
		"of another type": {`"matcher":"Bash","hooks":[{"type":"prompt",` + link + `}]`, "form"},
		"without a type":  {`"matcher":"Bash","hooks":[{` + link + `}]`, "form"},
	} {
		text := []byte(`{"hooks":{"PreToolUse":[{` + c.group + `}]}}`)
		plan := Read([]Home{{Name: "~/.claude", Kind: homes.Claude, Registration: text}}, posix())
		if len(plan.Guards) != 0 || len(plan.Problems) != 1 || !strings.Contains(plan.Problems[0], c.want) {
			t.Errorf("%s: guards = %v, problems = %q; want one problem with %s", name, plan.Guards, plan.Problems, c.want)
		}
	}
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
