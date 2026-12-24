//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// started is a proxy this launch started, held by a job object so that it can
// be stopped as a whole: headroom on Windows is a trampoline over its own
// children, and a recorded process id may be handed to someone else later. A
// job handle is never handed on.
//
// The job is a bonus, not the grip: a terminal that forbids its children their
// own job leaves us without one. Life and death are read from the child that
// os/exec already holds, so a launch that got no job still watches its proxy
// and can still end it.
type started struct {
	job     windows.Handle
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

// Stop ends the proxy and everything it started, by the job rather than by a
// process id. Without a job only the proxy itself can be ended.
func (s started) Stop() {
	switch {
	case s.job != 0:
		_ = windows.TerminateJobObject(s.job, 1)
		_ = windows.CloseHandle(s.job)
	case s.process != nil && s.Alive():
		_ = s.process.Kill()
	}
	if s.log != nil {
		s.log.Close()
	}
}

// Release lets the proxy live on: the job handle is closed without ending it.
// The job has no kill-on-close limit, so closing its handle leaves the proxy
// running.
func (s started) Release() {
	if s.job != 0 {
		_ = windows.CloseHandle(s.job)
	}
	if s.log != nil {
		s.log.Close()
	}
}

// Start starts a proxy detached from this launch's console, so it outlives the
// launch and never receives its Ctrl-C.
func (proxyHost) Start(command []string, env map[string]string, logPath string) (StartedProxy, error) {
	if err := os.MkdirAll(filepath.Dir(logPath), 0o755); err != nil {
		return nil, err
	}
	log, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, err
	}
	detached := uint32(windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP)
	var runner *exec.Cmd
	// Some terminals put their children in a job that ends with the window.
	// Breaking away keeps the proxy; a job that forbids it refuses the flag,
	// so the plain form is tried next.
	for _, flags := range []uint32{detached | windows.CREATE_BREAKAWAY_FROM_JOB, detached} {
		runner = exec.Command(command[0], command[1:]...) //nolint:gosec // G204: the headroom proxy this tool exists to start.
		runner.Env = environSlice(env)
		runner.Stdout, runner.Stderr = log, log
		runner.SysProcAttr = &syscall.SysProcAttr{CreationFlags: flags}
		if err = runner.Start(); err == nil {
			break
		}
	}
	if err != nil {
		log.Close()
		return nil, err
	}
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		_ = runner.Wait()
	}()
	proxy := started{process: runner.Process, log: log, gone: gone}
	// A second handle on our own child, only to put it into a job. os/exec
	// holds the child until it is waited for, so this process id is still the
	// proxy's. Failing here costs the job, not the grip on the proxy.
	//
	// Anything the proxy starts between its own start and this assignment
	// stays outside the job, and Stop() would leave it behind. os/exec leaves
	// no way to close that window of a few microseconds: starting the child
	// suspended would need its main thread's handle to resume it, and os/exec
	// does not give that out. The hooks launcher reached the same conclusion
	// (tools/agent-hooks/internal/launch/job_windows.go). It costs little
	// here: headroom spends its first moments opening a socket, and every
	// worker it starts later is started from inside the job.
	handle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(runner.Process.Pid)) //nolint:gosec // G115: a process id is never negative.
	if err != nil {
		return proxy, nil
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	if job, err := windows.CreateJobObject(nil, nil); err == nil {
		if windows.AssignProcessToJobObject(job, handle) == nil {
			proxy.job = job
		} else {
			_ = windows.CloseHandle(job)
		}
	}
	return proxy, nil
}
