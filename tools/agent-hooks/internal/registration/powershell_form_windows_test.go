//go:build windows

package registration_test

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registration"
)

// A copy of this test binary stands in for agent-hook.exe. These say what it
// answers.
const (
	standInExit   = "AGENT_HOOK_STAND_IN_EXIT"
	standInOutput = "AGENT_HOOK_STAND_IN_OUTPUT"
)

func TestMain(m *testing.M) {
	if code, err := strconv.Atoi(os.Getenv(standInExit)); err == nil {
		fmt.Print(os.Getenv(standInOutput))
		os.Exit(code)
	}
	os.Exit(m.Run())
}

// codexTail is what Codex 0.179 puts after a hook's command.
const codexTail = "\nif ($?) { exit 0 }\nif ($LASTEXITCODE) { exit $LASTEXITCODE }\nexit 1"

// Codex takes exit 0 with a deny JSON as a block, and lets the call go on
// after every other exit. So a guard that does not answer has to end in that
// JSON, in both PowerShells that Codex may pick.
func TestPowerShellRunsTheRenderedForm(t *testing.T) {
	base := t.TempDir()
	directory := filepath.Join(base, "it's a $home (日本語) & more", "dotfiles", "agent-hooks", "current", "codex")
	if err := os.MkdirAll(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	self, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	there := filepath.Join(directory, "agent-hook.exe")
	if err := os.WriteFile(there, self, 0o700); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(base, "dotfiles", "agent-hooks", "current", "codex", "agent-hook.exe")

	const answer = `{"hookSpecificOutput":{"permissionDecision":"deny","permissionDecisionReason":"日本語"}}`
	const failed = `"permissionDecisionReason":"agent-hook failed"`
	for _, shell := range []string{"pwsh", "powershell"} {
		path, err := exec.LookPath(shell)
		if err != nil {
			t.Logf("%s is not installed", shell)
			continue
		}
		for _, c := range []struct {
			name, hook, binary string
			exit               int
			output             string

			wantExit int
			want     string // what the output holds, or "" for no output
		}{
			{"a guard that passes", "command-guard", there, 0, "", 0, ""},
			{"a guard that blocks", "command-guard", there, 0, answer, 0, answer},
			{"a guard that fails", "command-guard", there, 7, "", 0, failed},
			{"a guard that exits 1", "files-guard", there, 1, "", 0, failed},
			{"a guard that is not there", "secrets-guard", missing, 0, "", 0, failed},
			{"rtk passes", "rtk", there, 0, "", 0, ""},
			{"rtk fails", "rtk", there, 7, "", 7, ""},
			{"rtk is not there", "rtk", missing, 0, "", 1, ""},
		} {
			t.Run(shell+"/"+c.name, func(t *testing.T) {
				t.Parallel()
				// Audited: the shell is this machine's PowerShell, and the
				// command is the renderer's, which this test is about.
				// nosemgrep: go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
				run := exec.Command(path, "-NoProfile", "-Command", codexCommand(t, c.hook, c.binary)+codexTail) //nolint:gosec // audited above
				run.Env = append(os.Environ(), standInExit+"="+strconv.Itoa(c.exit), standInOutput+"="+c.output)
				run.Stdin = strings.NewReader("{}\n")
				output, err := run.Output()
				var exited *exec.ExitError
				if err != nil && !errors.As(err, &exited) {
					t.Fatal(err)
				}
				if code := run.ProcessState.ExitCode(); code != c.wantExit {
					t.Errorf("exit %d, want %d", code, c.wantExit)
				}
				if text := string(output); c.want == "" && text != "" || !strings.Contains(text, c.want) {
					t.Errorf("it wrote %q, want %q", text, c.want)
				}
			})
		}
	}
}

// codexCommand is the command of one hook in Codex's registration for
// Windows, for the binary at path.
func codexCommand(t *testing.T, hook, path string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	args := []string{"--harness", "codex", "--os", "windows", "--shell", "powershell", "--binary", path}
	if exit := registration.Main(args, &stdout, &stderr); exit != 0 {
		t.Fatalf("render: exit %d: %s", exit, &stderr)
	}
	var fragment struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &fragment); err != nil {
		t.Fatal(err)
	}
	for _, blocks := range fragment.Hooks {
		for _, block := range blocks {
			for _, handler := range block.Hooks {
				if strings.Contains(handler.Command, "--hook "+hook) {
					return handler.Command
				}
			}
		}
	}
	t.Fatalf("no command runs %s:\n%s", hook, &stdout)
	return ""
}
