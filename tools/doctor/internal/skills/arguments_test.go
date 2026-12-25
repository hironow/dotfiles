package skills_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
)

func TestParseArguments(t *testing.T) {
	for line, wanted := range map[string]skills.Command{
		"place":                           {Name: skills.Place, Root: "."},
		"place --force --copy":            {Name: skills.Place, Root: ".", Force: true, Copy: true},
		"--root /x update --only review":  {Name: skills.Update, Root: "/x", Only: "review"},
		"--root=/x update --only=review":  {Name: skills.Update, Root: "/x", Only: "review"},
		"dump --allow-self-drop":          {Name: skills.Dump, Root: ".", AllowSelfDrop: true},
		"restore":                         {Name: skills.Restore, Root: "."},
		"check":                           {Name: skills.Check, Root: "."},
		"rex-setup --dry-run":             {Name: skills.RexSetup, Root: ".", DryRun: true},
		"rex-remove --dry-run":            {Name: skills.RexRemove, Root: ".", DryRun: true},
		"rex-status":                      {Name: skills.RexStatus, Root: "."},
		"--help":                          {Root: ".", Help: true},
		"place -h":                        {Name: skills.Place, Root: ".", Help: true},
		"rex-status --dry-run --force -h": {Name: skills.RexStatus, Root: ".", DryRun: true, Force: true, Help: true},
	} {
		got, err := skills.ParseArguments(strings.Fields(line))
		if err != nil || got != wanted {
			t.Errorf("%s: %+v (%v)", line, got, err)
		}
	}
}

func TestParseArgumentsRefuses(t *testing.T) {
	for line, why := range map[string]string{
		"":                            "name a command",
		"--force":                     "name a command",
		"install":                     `unknown argument "install"`,
		"place place":                 `unknown argument "place"`,
		"place review":                `unknown argument "review"`,
		"place --forced":              `unknown argument "--forced"`,
		"place --force=yes":           `unknown argument "--force=yes"`,
		"place --root":                "--root needs a value",
		"update --only=":              "--only needs a value",
		"place --only review":         "--only works with update only",
		"place --dry-run":             "--dry-run works with rex-setup or rex-remove only",
		"rex-status --dry-run":        "--dry-run works with rex-setup or rex-remove only",
		"rex-setup --force":           "skill lock flags do not apply to Rex",
		"rex-setup --copy":            "skill lock flags do not apply to Rex",
		"rex-setup --only x":          "skill lock flags do not apply to Rex",
		"rex-setup --allow-self-drop": "skill lock flags do not apply to Rex",
	} {
		if got, err := skills.ParseArguments(strings.Fields(line)); err == nil || err.Error() != why {
			t.Errorf("%q: %+v, %v, want %s", line, got, err, why)
		}
	}
}

func TestRexIsLookedUpInsideTheAppOnMacOSOnly(t *testing.T) {
	want(t, "Linux", skills.RexCommands("linux"), []string{"rex"})
	want(t, "macOS", skills.RexCommands("darwin"), []string{"rex", "/Applications/Rex.app/Contents/Helpers/Rex Server.rex/Contents/MacOS/rex"})
}

func TestRexArguments(t *testing.T) {
	want(t, "status", skills.Command{Name: skills.RexStatus}.RexArguments(), []string{"skill", "status"})
	want(t, "rehearsed setup", skills.Command{Name: skills.RexSetup, DryRun: true}.RexArguments(), []string{"skill", "setup", "--dry-run"})
}

func TestARehearsalLeadsNoChildToTheRealHomes(t *testing.T) {
	real := []string{"HOME=/real", "UserProfile=C:/real", "CLAUDE_CONFIG_DIR=/real/.claude", "XDG_CONFIG_HOME=/real/.config", "CODEX_HOME=/real/.codex", "GEMINI_HOME=/real/.gemini", "PATH=/bin", "HOMEBREW=1"}
	want(t, "rehearsal", skills.Rehearsal(real, "/tmp/home"), []string{"HOME=/tmp/home", "USERPROFILE=/tmp/home", "PATH=/bin", "HOMEBREW=1"})
	want(t, "a real run", skills.Rehearsal(real, ""), real)
}
