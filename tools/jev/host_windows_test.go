//go:build windows

package main

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
)

// shim puts a `.cmd` file in front of a program, the way npm and mise do, and
// returns its path.
func shim(t *testing.T, name, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "with a space", name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("@echo off\r\n"+body+"\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// sessionCommand is what a new `j-cc` really starts, JSON arguments and all.
func sessionCommand(t *testing.T, program, task string) []string {
	t.Helper()
	settings, err := json.Marshal(launch.ClaudeSettings(`'C:/Program Files/jev.exe' hook agent`))
	if err != nil {
		t.Fatal(err)
	}
	agents, err := json.Marshal(launch.WorkerAgents())
	if err != nil {
		t.Fatal(err)
	}
	command := launch.Command("claude", task, "high", launch.Sonnet,
		[]string{"--settings", string(settings), "--agents", string(agents)}, nil)
	command[0] = program
	return command
}

// Every new session gets JSON in two arguments. They have to arrive exactly as
// they were given when PATH holds a `.cmd` shim, which cmd.exe would not do.
func TestASessionBehindAMiseShimGetsItsArgumentsUnchanged(t *testing.T) {
	mise := shim(t, "mise.cmd", `if "%1 %2"=="which claude" echo `+thisProgram())
	t.Setenv("PATH", filepath.Dir(mise))
	claude := shim(t, "claude.cmd", "exit /b 9")
	for name, task := range map[string]string{
		"plain":              "write a lock",
		"what cmd.exe reads": `a & echo b | c > d < e ^ f && g || h (i) ; j , k = l`,
		"variables":          `%PATH% 100% %1 %* !PATH!`,
		"quotes":             `say "hello" and 'bye' "" """ "a & b" & "`,
		"backslashes":        `C:\a\ \" \\" \\\" \`,
		"Japanese":           `日本語の「引用」と 絵文字 🙂 を渡す`,
		"two lines":          "one\r\ntwo",
	} {
		t.Run(name, func(t *testing.T) {
			command := sessionCommand(t, claude, task)
			result, err := host{}.Run(command, playing("print-arguments"), "", time.Minute)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for line := range strings.Lines(result.Stdout) {
				arg, err := strconv.Unquote(strings.TrimSpace(line))
				if err != nil {
					t.Fatalf("%q: %v", line, err)
				}
				got = append(got, arg)
			}
			if !slices.Equal(got, command[1:]) {
				t.Fatalf("arrived:\n%q\nwant:\n%q\n%s", got, command[1:], result.Stderr)
			}
		})
	}
}

func TestABatchFileThatMiseDoesNotKnowIsRefused(t *testing.T) {
	for name, path := range map[string]string{
		"mise knows it not": filepath.Dir(shim(t, "mise.cmd", "exit /b 1")),
		"there is no mise":  t.TempDir(),
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("PATH", path)
			claude := shim(t, "claude.cmd", "exit /b 9")
			_, err := host{}.Run(sessionCommand(t, claude, "write a lock"), playing("print-arguments"), "", time.Minute)
			if err == nil || !strings.Contains(err.Error(), "batch file") {
				t.Fatalf("err = %v, want why it was not started", err)
			}
		})
	}
}
