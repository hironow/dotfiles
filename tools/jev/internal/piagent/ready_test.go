package piagent_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
)

func TestALaunchSaysWhyPiGetsNoKeyAndWhatCuresIt(t *testing.T) {
	const source = piagent.ExtensionMarker + "jev-sonnet-fallback\nconst a = 1\n"
	const destination = "/home/owner/.pi/agent/extensions/jev-sonnet-fallback.ts"
	for name, c := range map[string]struct {
		placed piagent.Placed
		says   []string
	}{
		"our link": {piagent.Placed{Link: true, LinkToSource: true}, nil},
		"nothing":  {piagent.Placed{}, []string{"not installed", "just pi-extensions-install"}},
		"an older copy": {
			piagent.Placed{File: true, Text: piagent.ExtensionMarker + "jev-sonnet-fallback\nold()\n"},
			[]string{"not this checkout's source", "just pi-extensions-install"},
		},
		"a person's file": {
			piagent.Placed{File: true, Text: "// mine\n"},
			[]string{"is not ours", "Move it aside"},
		},
		"a person's link": {
			piagent.Placed{Link: true, LinkTarget: "/home/owner/mine.ts"},
			[]string{"is not ours", "Move it aside"},
		},
		"a file with our file's name": {
			piagent.Placed{Link: true, LinkTarget: "/home/owner/jev-sonnet-fallback.ts"},
			[]string{"is not ours", "Move it aside"},
		},
		"the link of the main checkout": {
			piagent.Placed{Link: true, LinkTarget: "/home/owner/dotfiles/" + piagent.ExtensionSource},
			[]string{"another checkout (/home/owner/dotfiles/config/pi", "the jev that checkout built"},
		},
		"that link on Windows": {
			piagent.Placed{Link: true, LinkTarget: `C:\dotfiles\config\pi\extensions\jev-sonnet-fallback.ts`},
			[]string{"another checkout"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			state := piagent.ExtensionKeyState(source, c.placed)
			got := piagent.KeyAdvice(state, destination, c.placed)
			if (state == piagent.ExtensionCurrent) != (len(got) == 0) {
				t.Fatalf("state %q says %q", state, got)
			}
			for _, want := range c.says {
				if !strings.Contains(strings.Join(got, "\n"), want) {
					t.Errorf("it says %q, want %q in it", got, want)
				}
			}
			if strings.Contains(strings.Join(got, "\n"), "another checkout") && strings.Contains(got[0], "aside") {
				t.Errorf("it says to move a link that is right: %q", got)
			}
		})
	}
}

func TestTheCodexAgentsStartThisProgram(t *testing.T) {
	const program = `C:\dotfiles\output\jev\jev.exe`
	ours := `command: "` + piagent.YAMLQuoted(program) + `"`
	theirs := `command: "python3"`
	for name, c := range map[string]struct {
		texts []string
		want  bool
	}{
		"both":         {[]string{ours, ours}, true},
		"one is old":   {[]string{ours, theirs}, false},
		"one is there": {[]string{ours}, false},
		"none":         {nil, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := piagent.AgentsStart(program, c.texts); got != c.want {
				t.Errorf("AgentsStart = %v, want %v", got, c.want)
			}
		})
	}
}
