package launch_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
)

func TestReadCommand(t *testing.T) {
	for line, c := range map[string]struct {
		verb launch.Verb
		rest []string
	}{
		"launch claude write a lock": {launch.VerbLaunch, []string{"claude", "write", "a", "lock"}},
		"codex-exec":                 {launch.VerbCodexExec, nil},
		"codex-exec --sandbox x":     {launch.VerbCodexExec, []string{"--sandbox", "x"}},
		"verify headroom codex":      {launch.VerbVerify, []string{"headroom", "codex"}},
		"pi install":                 {launch.VerbPi, []string{"install"}},
		"hook agent":                 {launch.VerbHook, nil},
		"headroom dashboard":         {launch.VerbHeadroom, nil},
		"facts --json --source x":    {launch.VerbFacts, []string{"x"}},
		"help":                       {launch.VerbHelp, nil},
		"--help":                     {launch.VerbHelp, nil},
		"-h":                         {launch.VerbHelp, nil},
	} {
		t.Run(line, func(t *testing.T) {
			verb, rest, err := launch.ReadCommand(strings.Fields(line))
			if err != nil || verb != c.verb || !slices.Equal(rest, c.rest) {
				t.Errorf("ReadCommand = %q %q %v, want %q %q", verb, rest, err, c.verb, c.rest)
			}
		})
	}
}

func TestACommandLineThatCannotBeReadSaysHowToWriteIt(t *testing.T) {
	for line, want := range map[string]string{
		"":                        "usage: jev <command>",
		"fly":                     `unknown command "fly"`,
		"hook":                    "usage: jev hook agent",
		"hook other":              "usage: jev hook agent",
		"hook agent more":         "usage: jev hook agent",
		"headroom":                "usage: jev headroom dashboard",
		"facts":                   "usage: jev facts --json",
		"facts --json":            "usage: jev facts --json --source <dir>",
		"facts --json --from x":   "usage: jev facts --json --source <dir>",
		"facts --yaml --source x": "usage: jev facts --json --source <dir>",
	} {
		t.Run(line, func(t *testing.T) {
			_, _, err := launch.ReadCommand(strings.Fields(line))
			if err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("err = %v, want it to say %q", err, want)
			}
		})
	}
}

func TestAWordForAShell(t *testing.T) {
	for word, want := range map[string]string{
		"C:/a b/jev.exe": "'C:/a b/jev.exe'",
		"it's":           `'it'\''s'`,
		"$HOME":          "'$HOME'",
		"":               "''",
	} {
		if got := launch.ShellQuoted(word); got != want {
			t.Errorf("ShellQuoted(%q) = %s, want %s", word, got, want)
		}
	}
}
