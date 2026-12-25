package status

import "testing"

func TestTheRunnerOnlyAcceptsAPathThatEndsInAScript(t *testing.T) {
	for name, c := range map[string]struct {
		path  string
		level Level
		text  string
	}{
		"not set":      {"", Broken, "hook: not set in /r/.env"},
		"an argument":  {"/r/gc.sh --now", Broken, "hook: has arguments, so it is not a path — the runner rejects it: /r/gc.sh --now"},
		"no ending":    {"/r/gc", Broken, "hook: missing a .sh/.ps1/.js ending — the runner rejects it: /r/gc"},
		"a shell":      {"/r/gc.sh", Good, "hook: /r/gc.sh"},
		"a PowerShell": {`C:\r\gc.ps1`, Good, `hook: C:\r\gc.ps1`},
		"a node":       {"/r/gc.js", Good, "hook: /r/gc.js"},
	} {
		t.Run(name, func(t *testing.T) {
			got := Hook("/r/.env", c.path)
			if got.Level != c.level || got.Text != c.text {
				t.Errorf("got %d %q", got.Level, got.Text)
			}
		})
	}
}

func TestOnlyAJobSinceTheHookWasSetProvesAnything(t *testing.T) {
	for name, c := range map[string]struct {
		rejected, since int
		level           Level
	}{
		"rejected":  {2, 5, Broken},
		"accepted":  {0, 5, Good},
		"no job":    {0, 0, Doubt},
		"all of it": {5, 5, Broken},
	} {
		t.Run(name, func(t *testing.T) {
			if got := HookProof(c.rejected, c.since); got.Level != c.level {
				t.Errorf("%d %q", got.Level, got.Text)
			}
		})
	}
}

// The runner names the path it refused. A job log also carries the body of a
// pull request, so a search for the sentence alone turns the report red
// whenever someone writes about it.
func TestTheRefusalIsAnchoredOnThePath(t *testing.T) {
	if got := Rejection("/r/gc.sh"); got != "/r/gc.sh is not a valid path to a script" {
		t.Errorf("%q", got)
	}
}
