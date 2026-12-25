package aitools_test

import (
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/aitools"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

const (
	standard = `C:\Program Files\Git\bin\bash.exe`
	older    = `C:\Program Files (x86)\Git\bin\bash.exe`
	custom   = `D:\tools\Git\bin\bash.exe`
	scoop    = `C:\Users\u\scoop\apps\git\current\bin\bash.exe`
)

func TestClaudeCodeRunsTheFirstGitBashThatIsThere(t *testing.T) {
	const none = "WARN claude-git-bash - Claude Code finds no Git Bash, so its Bash tool is off and j-cc fails: "
	const install = none + `install Git for Windows, or set CLAUDE_CODE_GIT_BASH_PATH to its bin\bash.exe`
	falls := func(configured, to string) string {
		return "WARN claude-git-bash - CLAUDE_CODE_GIT_BASH_PATH=" + configured + " is not an existing bash, so Claude Code falls back to " + to + ": fix or unset it"
	}
	for name, one := range map[string]struct {
		bash aitools.GitBash
		want string
	}{
		"the default install":    {aitools.GitBash{Existing: []string{older, standard}}, "OK   claude-git-bash - Claude Code runs " + standard},
		"the 32 bit install":     {aitools.GitBash{Existing: []string{older}}, "OK   claude-git-bash - Claude Code runs " + older},
		"the configured one":     {aitools.GitBash{Configured: custom, Existing: []string{standard, custom}}, "OK   claude-git-bash - Claude Code runs " + custom},
		"a configured sh":        {aitools.GitBash{Configured: `D:/tools/Git/bin/SH.EXE`, Existing: []string{`D:/tools/Git/bin/SH.EXE`}}, "OK   claude-git-bash - Claude Code runs D:/tools/Git/bin/SH.EXE"},
		"a configured name":      {aitools.GitBash{Configured: "bash", Existing: []string{"bash"}}, "OK   claude-git-bash - Claude Code runs bash"},
		"one that is not there":  {aitools.GitBash{Configured: custom, Existing: []string{standard}}, falls(custom, standard)},
		"one that is no bash":    {aitools.GitBash{Configured: `D:\zsh.exe`, Existing: []string{`D:\zsh.exe`, standard}}, falls(`D:\zsh.exe`, standard)},
		"the one beside git":     {aitools.GitBash{Git: `D:\tools\Git\cmd\git.exe`, Existing: []string{custom}}, "OK   claude-git-bash - Claude Code runs " + custom},
		"git is a shim of scoop": {aitools.GitBash{Git: `C:\Users\u\scoop\shims\git.exe`, Home: `C:\Users\u`, Existing: []string{scoop}}, none + "just harden-env (sets CLAUDE_CODE_GIT_BASH_PATH=" + scoop + " for the User)"},
		"the sh of this shell":   {aitools.GitBash{Sh: `D:\tools\Git\usr\bin\sh.exe`, Home: `C:\Users\u`, Existing: []string{scoop, custom}}, none + "just harden-env (sets CLAUDE_CODE_GIT_BASH_PATH=" + custom + " for the User)"},
		"the sh beside its bash": {aitools.GitBash{Sh: `D:\tools\Git\bin\sh.exe`, Existing: []string{custom}}, none + "just harden-env (sets CLAUDE_CODE_GIT_BASH_PATH=" + custom + " for the User)"},
		"nobody has a bash":      {aitools.GitBash{Configured: custom, Home: `C:\Users\u`}, install},
	} {
		facts := complete()
		facts.Host.OS, facts.UserEnv, facts.GitBash = machine.Windows, aitools.TelemetryOff(), one.bash
		if got := shown(aitools.Report(facts)); !slices.Contains(got, one.want) {
			t.Errorf("%s: it does not say %q: %q", name, one.want, got[len(got)-5:])
		}
	}
}

func TestThePlacesOfAGitBash(t *testing.T) {
	bash := aitools.GitBash{Configured: custom, Git: `E:\Git\cmd\git.exe`, Sh: `F:\Git\usr\bin\sh.exe`, Home: `C:\Users\u`}
	want := []string{custom, standard, older, `E:\Git\bin\bash.exe`, `F:\Git\bin\bash.exe`, scoop}
	if got := bash.Places(); !slices.Equal(got, want) {
		t.Errorf("it looks at %q, want %q", got, want)
	}
	if got := (aitools.GitBash{Home: "C:/Users/u"}).Places(); !slices.Equal(got, []string{standard, older, scoop}) {
		t.Errorf("with nothing on PATH it looks at %q", got)
	}
}

func TestHardenEnvSetsAGitBashOnlyWhereClaudeCodeFindsNone(t *testing.T) {
	for name, one := range map[string]struct {
		user     string
		existing []string
		want     string
	}{
		"nothing is found":      {"", []string{scoop}, scoop},
		"Claude Code finds one": {"", []string{scoop, standard}, ""},
		"a person has set one":  {`D:\gone\bash.exe`, []string{scoop}, ""},
		"there is none to set":  {"", nil, ""},
	} {
		bash := aitools.GitBash{Home: `C:\Users\u`, Existing: one.existing}
		if got := bash.ToSet(one.user); got != one.want {
			t.Errorf("%s: %q, want %q", name, got, one.want)
		}
	}
}

func TestTheConfiguredGitBashComesFromTheShellOrTheHome(t *testing.T) {
	homes := []aitools.ClaudeHome{
		{Folder: ".claude-work", Settings: body(`{"env": {"CLAUDE_CODE_GIT_BASH_PATH": "work"}}`)},
		{Folder: ".claude", Settings: body(`{"env": {"CLAUDE_CODE_GIT_BASH_PATH": "home"}}`)},
	}
	for name, one := range map[string]struct {
		environment []string
		homes       []aitools.ClaudeHome
		want        string
	}{
		"the shell":        {[]string{"CLAUDE_CODE_GIT_BASH_PATH=shell"}, homes, "shell"},
		"the home":         {nil, homes, "home"},
		"another home":     {nil, homes[:1], ""},
		"an empty setting": {[]string{"CLAUDE_CODE_GIT_BASH_PATH="}, homes, "home"},
	} {
		if got := aitools.ConfiguredGitBash(one.environment, one.homes); got != one.want {
			t.Errorf("%s: %q, want %q", name, got, one.want)
		}
	}
}
