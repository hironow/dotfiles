package diagnosis

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/aitools"
	"github.com/hironow/dotfiles/tools/doctor/internal/codexhooks"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

// started are the command lines of checkers.
func started(checkers []Checker) []string {
	var lines []string
	for _, checker := range checkers {
		lines = append(lines, checker.Program+" "+strings.Join(checker.Args, " "))
	}
	return lines
}

func TestOnlyTheAgentsOnPathAreChecked(t *testing.T) {
	t.Parallel()
	const (
		trust   = "uv run --frozen /c/scripts/codex_hooks_trust.py --check"
		sandbox = "uv run --frozen /c/scripts/codex_sandbox_tools.py --check"
	)
	for _, c := range []struct {
		system machine.OS
		onPath []string
		want   []string
	}{
		{machine.Linux, nil, nil},
		{machine.Linux, []string{"codex"}, []string{trust}},
		{machine.Windows, []string{"codex"}, []string{trust, sandbox}},
		{machine.Darwin, []string{"claude"}, []string{
			"/c/output/doctor/agent-plugins claude --check --root /c",
			"/c/output/doctor/agent-plugins headroom-mcp --check --root /c",
		}},
		{machine.Windows, AgentClis(), []string{
			trust, sandbox,
			"/c/output/doctor/agent-plugins.exe claude --check --root /c",
			"/c/output/doctor/agent-plugins.exe headroom-mcp --check --root /c",
		}},
	} {
		if got := started(AgentCheckers(machine.Host{OS: c.system}, "/c", c.onPath)); !slices.Equal(got, c.want) {
			t.Errorf("%s with %q runs\n%q\nwant\n%q", c.system, c.onPath, got, c.want)
		}
	}
}

func TestAnAgentsCheckerIsBelievedWithItsWarningsAndNotWithoutALine(t *testing.T) {
	t.Parallel()
	for _, checker := range AgentCheckers(machine.Host{OS: machine.Windows}, "/c", AgentClis()) {
		for want, answer := range map[string]machine.Answer{
			"WARN a - b":                   {Found: true, ExitCode: 1, Stdout: "WARN a - b\n"},
			"exit 1":                       {Found: true, ExitCode: 1, Stderr: "Traceback"},
			"exit 2":                       {Found: true, ExitCode: 2, Stdout: "ERR  a - unknown\n"},
			"just doctor-build uv missing": {ExitCode: 127},
		} {
			got := Checked{Checker: checker, Answer: answer}.findings()
			last := got[len(got)-1].Line
			fits := strings.Contains(last.String(), want) || strings.Contains(want, "uv missing") &&
				(strings.HasSuffix(last.Detail, "just doctor-build") || strings.HasPrefix(last.Detail, "uv missing"))
			if !fits {
				t.Errorf("%s with %+v says %s, want %q", checker.name, answer, last, want)
			}
		}
	}
}

func TestTheSetupOfEveryAgentIsPartOfTheAiTools(t *testing.T) {
	t.Parallel()
	windows := machine.Host{OS: machine.Windows}
	read := AiTooling{
		Tools: aitools.Facts{Host: windows}, OnPath: AgentClis(), CodexHooks: codexhooks.Facts{Listing: said("{")},
		Checked: []Checked{{Checker: AgentCheckers(windows, "/c", []string{"claude"})[0], Answer: said("OK   a - b")}},
	}
	tools := names(aitools.Report(read.Tools))
	if got, want := names(AiToolLines(read)), append(slices.Clone(tools), "a", codexhooks.Name); !slices.Equal(got, want) {
		t.Errorf("lines = %q, want %q", got, want)
	}
	read.OnPath, read.Checked = nil, nil
	lines := AiToolLines(read)
	if got, want := names(lines), append(slices.Clone(tools), "codex-hooks", "claude-plugins"); !slices.Equal(got, want) {
		t.Errorf("without an agent: lines = %q, want %q", got, want)
	}
	if last := lines[len(lines)-1].Line.String(); last != "INFO claude-plugins - claude not on PATH; skipped" {
		t.Errorf("without an agent: %s", last)
	}
}
