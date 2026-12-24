//go:build !windows

package main

import (
	"context"
	"os/exec"
	"syscall"
)

// Replace hands this process over to the host. The launcher is gone from then
// on, so Ctrl-C, the exit code and the terminal all behave exactly as they
// would without it.
func (host) Replace(command []string, env map[string]string) (int, error) {
	program, err := exec.LookPath(command[0])
	if err != nil {
		return 1, err
	}
	return 0, syscall.Exec(program, command, environSlice(env)) //nolint:gosec // G204: this port exists to run the command its caller built.
}

// programCommand prepares one program to run.
func programCommand(ctx context.Context, command []string) (*exec.Cmd, error) {
	return exec.CommandContext(ctx, command[0], command[1:]...), nil //nolint:gosec // G204: this port exists to run the command its caller built.
}
