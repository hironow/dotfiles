//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// detach puts a helper in a session of its own, off the launch's terminal.
func detach(runner *exec.Cmd) {
	runner.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
