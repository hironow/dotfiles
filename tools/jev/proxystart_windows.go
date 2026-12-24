//go:build windows

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"
)

// stillActive is what Windows reports for a process that has not exited.
const stillActive = 259

// started is a proxy this launch started, held by a job object so that it can
// be stopped as a whole: headroom on Windows is a trampoline over its own
// children, and a recorded process id may be handed to someone else later. A
// job handle is never handed on.
type started struct {
	job     windows.Handle
	process windows.Handle
	log     *os.File
}

func (s started) Alive() bool {
	if s.process == 0 {
		return false
	}
	var code uint32
	if err := windows.GetExitCodeProcess(s.process, &code); err != nil {
		return false
	}
	return code == stillActive
}

// Stop ends the proxy and everything it started, by the job rather than by a
// process id.
func (s started) Stop() {
	if s.job != 0 {
		_ = windows.TerminateJobObject(s.job, 1)
		_ = windows.CloseHandle(s.job)
	}
	if s.process != 0 {
		_ = windows.CloseHandle(s.process)
	}
	if s.log != nil {
		s.log.Close()
	}
}

// release lets the proxy live on: the handles are closed without ending it.
// The job has no kill-on-close limit, so closing its handle leaves the proxy
// running.
func (s started) Release() {
	if s.job != 0 {
		_ = windows.CloseHandle(s.job)
	}
	if s.process != 0 {
		_ = windows.CloseHandle(s.process)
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
		runner = exec.Command(command[0], command[1:]...)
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
	proxy := started{log: log}
	handle, err := windows.OpenProcess(
		windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE|windows.PROCESS_QUERY_INFORMATION,
		false, uint32(runner.Process.Pid))
	if err != nil {
		// Without a handle the proxy still runs; it just cannot be stopped
		// from here. That is better than failing the launch.
		return proxy, nil
	}
	proxy.process = handle
	if job, err := windows.CreateJobObject(nil, nil); err == nil {
		if windows.AssignProcessToJobObject(job, handle) == nil {
			proxy.job = job
		} else {
			_ = windows.CloseHandle(job)
		}
	}
	return proxy, nil
}
