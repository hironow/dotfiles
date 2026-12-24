//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// Replace hands this process over to the host. The launcher is gone from then
// on, so Ctrl-C, the exit code and the terminal all behave exactly as they
// would without it.
func (host) Replace(command []string, env map[string]string) (int, error) {
	program := command[0]
	if resolved, err := exec.LookPath(program); err == nil {
		program = resolved
	}
	return 0, syscall.Exec(program, command, environSlice(env))
}
