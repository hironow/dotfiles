package homes_test

import (
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
)

func wantList(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func TestARehearsalLeadsNoChildToTheRealHomes(t *testing.T) {
	real := []string{"HOME=/real", "UserProfile=C:/real", "CLAUDE_CONFIG_DIR=/real/.claude", "XDG_CONFIG_HOME=/real/.config", "CODEX_HOME=/real/.codex", "GEMINI_HOME=/real/.gemini", "PI_CODING_AGENT_DIR=/real/.pi/agent", "PATH=/bin", "HOMEBREW=1"}
	wantList(t, "a rehearsal", homes.Rehearsal(real, "/tmp/home"), []string{"HOME=/tmp/home", "USERPROFILE=/tmp/home", "PATH=/bin", "HOMEBREW=1"})
	wantList(t, "a real run", homes.Rehearsal(real, ""), real)
}

func TestTheEnvironmentOfAClaudeNamesItsHomeOrNone(t *testing.T) {
	started := []string{"PATH=/bin", "claude_config_dir=/home/me/.claude", "TERM=dumb"}
	wantList(t, "a plain claude", homes.PlainClaude(started), []string{"PATH=/bin", "TERM=dumb"})
	wantList(t, "the claude of a home", homes.ClaudeAt(started, "/home/me/.claude-work"),
		[]string{"PATH=/bin", "TERM=dumb", "CLAUDE_CONFIG_DIR=/home/me/.claude-work"})
}

func TestAnAgentKeepsItsThingsInTheHomeUnlessTold(t *testing.T) {
	for set, want := range map[string][]string{
		"PATH=/bin":               {"/home/me/.pi/agent", "/home/me/.codex"},
		"PI_CODING_AGENT_DIR=":    {"/home/me/.pi/agent", "/home/me/.codex"},
		"PI_CODING_AGENT_DIR=/pi": {"/pi", "/home/me/.codex"},
		"CODEX_HOME=":             {"/home/me/.pi/agent", "/home/me/.codex"},
		"CODEX_HOME=/codex":       {"/home/me/.pi/agent", "/codex"},
	} {
		wantList(t, "with "+set, []string{homes.PiAgent([]string{set}, "/home/me"), homes.CodexHome([]string{set}, "/home/me")}, want)
	}
}

func TestAnEmptyVariableIsAnUnsetOne(t *testing.T) {
	environment := []string{"PATH=/bin", "CODEX_HOME=/elsewhere=x", "PI_CODING_AGENT_DIR="}
	for name, want := range map[string]string{"CODEX_HOME": "/elsewhere=x", "PI_CODING_AGENT_DIR": "", "HOME": "", "PAT": ""} {
		if got := homes.Value(environment, name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

func TestOnlyWindowsReadsANameInAnyCase(t *testing.T) {
	environment := []string{"Path=/bin", "do_not_track=1", "=C:=C:/x"}
	for system, want := range map[string][]string{"windows": {"/bin", "1"}, "linux": {"", ""}, "darwin": {"", ""}} {
		readable := homes.Readable(system, environment)
		wantList(t, "on "+system, []string{homes.Value(readable, "PATH"), homes.Value(readable, "DO_NOT_TRACK")}, want)
	}
	wantList(t, "the environment itself", environment, []string{"Path=/bin", "do_not_track=1", "=C:=C:/x"})
}
