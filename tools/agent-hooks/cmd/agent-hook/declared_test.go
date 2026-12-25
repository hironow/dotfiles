package main_test

import (
	"bytes"
	"errors"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/codexpolicy"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/guardcorpus"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
)

// declared are the commands that a release has registered for Codex's guards,
// one for each form so far. A running Codex keeps the command of its start,
// and the home's link moves to the next release under it, so every release
// has to answer them all. A new form is added, and none is taken away.
func declared(shell string) []string {
	return map[string][]string{
		"sh":         {`'BINARY' codex pre --hook HOOK || { printf '%s\n' 'agent-hook failed' >&2; exit 2; }`},
		"powershell": {`& 'BINARY' codex pre --hook HOOK; if ($LASTEXITCODE -ne 0) { '{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"agent-hook failed"}}' }`},
	}[shell]
}

func command(form, binary, hook string) string {
	return strings.NewReplacer("BINARY", binary, "HOOK", hook).Replace(form)
}

func TestEveryFormThatThisReleaseDeclaresIsKept(t *testing.T) {
	for _, c := range []struct{ os, shell, link string }{
		{"linux", "sh", "/state/dotfiles/agent-hooks/current/codex/agent-hook"},
		{"darwin", "sh", "/state/dotfiles/agent-hooks/current/codex/agent-hook"},
		{"windows", "powershell", `C:\state\dotfiles\agent-hooks\current\codex\agent-hook.exe`},
	} {
		rendered := runBinary(t, nil, "render", "--harness", "codex", "--os", c.os, "--shell", c.shell, "--binary", c.link)
		file, err := registrationfile.Parse([]byte(rendered.Stdout))
		if err != nil {
			t.Fatalf("%v: %+v", err, rendered)
		}
		var kept, got []string
		for _, hook := range []string{"files-guard", "secrets-guard", "command-guard"} {
			for _, form := range declared(c.shell) {
				kept = append(kept, command(form, c.link, hook))
			}
		}
		for _, event := range codexpolicy.Guards(file.Hooks()) {
			for _, group := range event.Groups {
				for _, handler := range group.Handlers {
					got = append(got, handler.Command)
				}
			}
		}
		if len(got) != 3 || slices.ContainsFunc(got, func(command string) bool { return !slices.Contains(kept, command) }) {
			t.Errorf("%s declares a form that is not kept: %q", c.os, got)
		}
	}
}

func TestEveryFormThatAReleaseDeclaredStillBlocks(t *testing.T) {
	shell, start := "sh", []string{"sh", "-c"}
	if runtime.GOOS == "windows" {
		shell, start = "powershell", []string{"powershell", "-NoProfile", "-Command"}
	}
	payloads := guardcorpus.Payloads(t)
	for _, hook := range []string{"files-guard", "secrets-guard", "command-guard"} {
		blocked := slices.IndexFunc(payloads, func(p guardcorpus.Payload) bool {
			return slices.ContainsFunc(p.Runs, func(run guardcorpus.PayloadRun) bool {
				return run.Harness == "codex" && run.Hook == hook && strings.Contains(run.ExpectedGo.Stdout, `"deny"`)
			})
		})
		if blocked < 0 {
			t.Fatalf("no payload is one that Codex's %s blocks", hook)
		}
		for _, form := range declared(shell) {
			t.Run(hook, func(t *testing.T) {
				t.Parallel()
				// Audited: the shell is this machine's, and the command is one
				// of the forms above with the binary that this test built.
				// nosemgrep: go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
				run := exec.Command(start[0], append(slices.Clone(start[1:]), command(form, binary, hook))...) //nolint:gosec // audited above
				run.Dir = t.TempDir()
				run.Stdin = bytes.NewReader(payloads[blocked].Stdin)
				answer, err := run.Output()
				var exited *exec.ExitError
				if err != nil && !errors.As(err, &exited) {
					t.Fatal(err)
				}
				if text := string(answer); run.ProcessState.ExitCode() != 0 || !strings.Contains(text, `"deny"`) || strings.Contains(text, "agent-hook failed") {
					t.Errorf("%s: exit %d, %q", payloads[blocked].Name, run.ProcessState.ExitCode(), text)
				}
			})
		}
	}
}
