package status

import (
	"strings"
	"testing"
)

// A file that is there and cannot be read is not a file that was never
// written: the report says which file it is and why it stayed shut.
func TestAFileThatCannotBeReadNamesItselfAndTheReason(t *testing.T) {
	if lines := Unreadable(nil); lines != nil {
		t.Errorf("%v", lines)
	}
	lines := Unreadable([]Unread{{Path: `C:\r\.runner`, Reason: "Access is denied."}})
	if len(lines) != 1 || lines[0].Level != Doubt {
		t.Fatalf("%+v", lines)
	}
	for _, want := range []string{`C:\r\.runner`, "Access is denied."} {
		if !strings.Contains(lines[0].Text, want) {
			t.Errorf("no %q in %q", want, lines[0].Text)
		}
	}
}

// While a file of an install stayed shut, the report says that and nothing
// else about that install: a verdict built on a file it could not read would
// send a reader after the wrong cure.
func TestAnInstallWithAShutFileGetsNoOtherVerdict(t *testing.T) {
	const shut = "Access is denied."
	t.Run("windows", func(t *testing.T) {
		side := working()
		side.Runners[0].Configured = false
		side.Runners[0].Unread = []Unread{{Path: `C:\Users\ci\actions-runner-win\.runner`, Reason: shut}}
		got := text(side.Lines())
		if !strings.Contains(got, shut) {
			t.Errorf("the reason is missing:\n%s", got)
		}
		for _, gone := range []string{"was never configured", "service", "hook"} {
			if strings.Contains(got, gone) {
				t.Errorf("still claims %q:\n%s", gone, got)
			}
		}
	})
	t.Run("linux", func(t *testing.T) {
		side := healthy()
		side.Installs[0].Hook = ""
		side.Installs[0].Unread = []Unread{{Path: "/home/ci/actions-runner/.env", Reason: shut}}
		got := text(side.Lines())
		if !strings.Contains(got, shut) {
			t.Errorf("the reason is missing:\n%s", got)
		}
		if strings.Contains(got, "hook: not set") {
			t.Errorf("still claims the hook:\n%s", got)
		}
	})
}
