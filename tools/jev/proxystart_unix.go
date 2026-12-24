//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// started is a proxy this launch started.
type started struct {
	process *os.Process
	log     *os.File
}

func (s started) Alive() bool {
	// Signal 0 asks whether the process is still there.
	return s.process != nil && s.process.Signal(syscall.Signal(0)) == nil
}

// Stop ends the proxy and every process it started: it leads its own session.
func (s started) Stop() {
	if s.process != nil {
		_ = syscall.Kill(-s.process.Pid, syscall.SIGTERM)
	}
	if s.log != nil {
		s.log.Close()
	}
}

// Release lets the proxy live on.
func (s started) Release() {
	if s.log != nil {
		s.log.Close()
	}
}

// Start starts a proxy in a session of its own, so it outlives this launch and
// hears nothing the launch's terminal sends.
func (proxyHost) Start(command []string, env map[string]string, logPath string) (StartedProxy, error) {
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return nil, err
	}
	log, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	runner := exec.Command(command[0], command[1:]...)
	runner.Env = environSlice(env)
	runner.Stdin = nil
	runner.Stdout, runner.Stderr = log, log
	runner.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := runner.Start(); err != nil {
		log.Close()
		return nil, err
	}
	return started{process: runner.Process, log: log}, nil
}
