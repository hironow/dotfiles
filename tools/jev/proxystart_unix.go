//go:build !windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// started is a proxy this launch started. The launch reaps it, so a proxy that
// has finished is really gone and not a zombie: signal 0 would still succeed
// for a zombie, and awaitProxy would then wait out the whole limit for a proxy
// that died in its first second.
type started struct {
	process *os.Process
	log     *os.File
	// gone is closed once the proxy has been waited for.
	gone <-chan struct{}
}

func (s started) Alive() bool {
	if s.process == nil {
		return false
	}
	select {
	case <-s.gone:
		return false
	default:
		return true
	}
}

// Stop ends the proxy and every process it started: it leads its own session.
// A proxy that has already been reaped is left alone: its process id may
// belong to somebody else by now, and the session died with it.
func (s started) Stop() {
	if s.process != nil && s.Alive() {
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
	runner := exec.Command(command[0], command[1:]...) //nolint:gosec // G204: the headroom proxy this tool exists to start.
	runner.Env = environSlice(env)
	runner.Stdin = nil
	runner.Stdout, runner.Stderr = log, log
	runner.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := runner.Start(); err != nil {
		log.Close()
		return nil, err
	}
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		_ = runner.Wait()
	}()
	return started{process: runner.Process, log: log, gone: gone}, nil
}
