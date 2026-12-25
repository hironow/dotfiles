package plugins_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/plugins"
)

func TestTheCommandLineIsReadWhole(t *testing.T) {
	for line, want := range map[string]plugins.Command{
		"claude":                    {Name: "claude", Root: "."},
		"claude --check --egm-only": {Name: "claude", Root: ".", Check: true, EgmOnly: true},
		"--check codex-agy":         {Name: "codex-agy", Root: ".", Check: true},
		"headroom-mcp --root /x":    {Name: "headroom-mcp", Root: "/x"},
		"--root=/x=y mcp --check":   {Name: "mcp", Root: "/x=y", Check: true},
		"--help":                    {Root: ".", Help: true},
		"-h codex-agy --egm-only":   {Name: "codex-agy", Root: ".", EgmOnly: true, Help: true},
	} {
		if got, err := plugins.ParseArguments(strings.Fields(line)); err != nil || got != want {
			t.Errorf("%s = %+v, %v; want %+v", line, got, err, want)
		}
	}
}

func TestAMistypedCommandStartsNothing(t *testing.T) {
	for line, want := range map[string]string{
		"":                   "name a command",
		"--check":            "name a command",
		"claude --chek":      `unknown argument "--chek"`,
		"claude --check=yes": `unknown argument "--check=yes"`,
		"codex":              `unknown argument "codex"`,
		"claude mcp":         "two commands",
		"claude --root":      "--root needs a value",
		"claude --root=":     "--root needs a value",
		"mcp --egm-only":     "--egm-only works with claude only",
	} {
		if got, err := plugins.ParseArguments(strings.Fields(line)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q = %+v, %v; want an error with %q", line, got, err, want)
		}
	}
}
