package main

import (
	"context"
	"crypto/rand"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/shellchoice"
)

// codexShell is the PowerShell that Codex runs a hook with on this machine.
type codexShell struct{}

const probeLimit = 30 * time.Second

// Unready starts the shell as Codex starts a hook, and hands it a token.
func (codexShell) Unready() string {
	files := shellchoice.Installed()
	for i, path := range files {
		files[i] = fileAt(path)
	}
	shell := shellchoice.Choose(shellchoice.Machine{
		Named:      fileAt(os.Getenv("CODEX_POWERSHELL_PATH")),
		Pwsh:       onPath("pwsh"),
		PowerShell: onPath("powershell"),
		Files:      files,
	})
	if shell == "" {
		return shellchoice.Unready("", "", "", "")
	}
	token := rand.Text()
	args := shellchoice.Probe(shell, token)
	ctx, cancel := context.WithTimeout(context.Background(), probeLimit)
	defer cancel()
	// Audited: the program is the PowerShell that Codex itself would start,
	// and the command is a constant around a token made here.
	// nosemgrep: dangerous-exec-command, go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	probe := exec.CommandContext(ctx, args[0], args[1:]...) //nolint:gosec // G204: audited above
	probe.Stdin = strings.NewReader(token + "\n")
	probe.WaitDelay = time.Second
	output, err := probe.Output()
	failure := ""
	if err != nil {
		failure = errors.Join(err, ctx.Err()).Error()
	}
	return shellchoice.Unready(shell, string(output), failure, token)
}

// fileAt is path when a file is there, and empty when not.
func fileAt(path string) string {
	info, err := os.Stat(path) //nolint:gosec // G703: Codex starts the file that this variable names, and here it is only looked at
	if err != nil || !info.Mode().IsRegular() {
		return ""
	}
	return path
}

// onPath is where PATH finds a program, and empty when it does not.
func onPath(name string) string {
	path, err := exec.LookPath(name)
	if err != nil {
		return ""
	}
	return path
}
