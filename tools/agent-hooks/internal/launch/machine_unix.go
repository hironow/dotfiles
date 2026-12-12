//go:build !windows

package launch

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/user"
	"runtime"
	"syscall"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/process"
)

// Run owns a process group until its output is read and its leader is reaped.
func (ExecMachine) Run(command process.Command) (process.Result, error) {
	ctx, cancel := commandContext(command)
	defer cancel()
	if err := ctx.Err(); err != nil {
		return process.Result{}, err
	}
	// Audited: hooks run the programs found on PATH or returned by mise,
	// with the same arguments as the scripts they replace. Payloads reach
	// arguments or stdin, never the executable path. No shell is invoked here.
	// nosemgrep: dangerous-exec-command, go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	cmd := exec.Command(command.Path) //nolint:gosec // G204: audited above
	cmd.Args, cmd.Dir = command.Args, command.Dir
	// This background process group can stop on /dev/tty reads or writes
	// until the deadline; rtk, uv, ruff, and gofmt do not access the terminal.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	pipes, err := openCommandPipes(cmd, command)
	if err != nil {
		return process.Result{}, err
	}
	defer pipes.close()
	if err := cmd.Start(); err != nil {
		return process.Result{}, err
	}
	drained := pipes.serve(command.Stdin)
	err = finishProcess(unixProcess{cmd: cmd}, drained, ctx.Done())
	pipes.close()
	<-drained
	if pipes.stdinDone != nil {
		<-pipes.stdinDone
	}
	if ctx.Err() != nil {
		return process.Result{}, ctx.Err()
	}
	result := pipes.result()
	var exitErr *exec.ExitError
	switch {
	case err == nil:
		return result, nil
	case errors.Is(err, exec.ErrWaitDelay), errors.Is(err, errors.ErrUnsupported):
		return process.Result{}, err
	case errors.As(err, &exitErr):
		result.Exit, result.Signaled = exitErr.ExitCode(), signaled(exitErr)
		return result, nil
	default:
		return process.Result{}, err
	}
}

type unixProcess struct {
	cmd *exec.Cmd
}

func (p unixProcess) WaitExit() error { return waitExit(p.cmd.Process.Pid) }

func (p unixProcess) KillGroup() (error, error) {
	pid := p.cmd.Process.Pid
	groupErr := syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(groupErr, syscall.ESRCH) {
		groupErr = nil
	}
	// The unreaped leader still owns its PID, even if it left the group.
	leaderErr := syscall.Kill(pid, syscall.SIGKILL)
	if errors.Is(leaderErr, syscall.ESRCH) {
		leaderErr = nil
	}
	if groupErr != nil {
		groupErr = fmt.Errorf("kill process group %d: %w", pid, groupErr)
	}
	if leaderErr != nil {
		leaderErr = fmt.Errorf("kill group leader %d: %w", pid, leaderErr)
	}
	return groupErr, leaderErr
}

func signalErrors(group, leader error, exitedOnDarwin bool) error {
	if exitedOnDarwin {
		if errors.Is(group, syscall.EPERM) {
			group = nil
		}
		if errors.Is(leader, syscall.EPERM) {
			leader = nil
		}
	}
	return errors.Join(group, leader)
}

func (p unixProcess) Reap() error { return p.cmd.Wait() }

// processLifetime keeps the group ID reserved until its owner finishes cleanup.
type processLifetime interface {
	WaitExit() error
	KillGroup() (error, error)
	Reap() error
}

// finishProcess is the only owner that signals the group and reaps its leader.
func finishProcess(life processLifetime, drained <-chan struct{}, deadline <-chan struct{}) error {
	exited := make(chan error, 1)
	go func() { exited <- life.WaitExit() }()
	var exitErr, killErr, limitErr error
	select {
	case exitErr = <-exited:
	case <-deadline:
		limitErr = context.DeadlineExceeded
		group, leader := life.KillGroup()
		killErr = signalErrors(group, leader, false)
		exitErr = <-exited
	}
	if exitErr == nil {
		delay := time.NewTimer(waitDelay)
		defer delay.Stop()
		select {
		case <-drained:
		case <-deadline:
			limitErr = context.DeadlineExceeded
		case <-delay.C:
			limitErr = fmt.Errorf("command output pipes stayed open after exit: %w", exec.ErrWaitDelay)
		}
	}
	group, leader := life.KillGroup()
	// macOS returns EPERM for a group with only an unreaped leader, or with
	// members this user cannot signal (such as a setuid descendant). Keep the
	// command's result in both cases; the latter is a known cleanup limit.
	cleanupErr := signalErrors(group, leader, exitErr == nil && runtime.GOOS == "darwin")
	killErr = errors.Join(killErr, cleanupErr)
	reapErr := life.Reap()
	return errors.Join(limitErr, exitErr, killErr, reapErr)
}

// signaled reports whether a signal ended the process.
func signaled(exitErr *exec.ExitError) bool {
	status, ok := exitErr.Sys().(syscall.WaitStatus)
	return ok && status.Signaled()
}

// xOK is access(2)'s X_OK.
const xOK = 0x1

// LookPath finds a program on PATH as Python's shutil.which and bash do
// (process.Search), not as Go's exec.LookPath, which cleans each candidate
// and so can find another program through "link/..".
func (ExecMachine) LookPath(name string) (process.Program, bool) {
	return process.Search(os.Getenv("PATH"), name, isExecutableFile)
}

// isExecutableFile is shutil.which's check: an existing non-directory that
// access(2) lets this process execute.
func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && syscall.Access(path, xOK) == nil
}

// IsExecutable is os.access(path, X_OK).
func (ExecMachine) IsExecutable(path string) bool {
	return syscall.Access(path, xOK) == nil
}

// HomeDir is Node's os.homedir() (libuv's uv_os_homedir): $HOME when it
// is set, even to "", else the password entry's home directory. Built
// without cgo, os/user reads /etc/passwd, which may not list the user (macOS
// keeps users elsewhere); then the home is unknown, and a ~ path is not
// resolved, which the files guard blocks.
func (ExecMachine) HomeDir() (string, bool) {
	if home, ok := os.LookupEnv("HOME"); ok {
		return home, true
	}
	current, err := user.Current()
	if err != nil || current.HomeDir == "" {
		return "", false
	}
	return current.HomeDir, true
}

// Getwd is the physical working directory, as Python's os.getcwd: the
// kernel's, never $PWD's spelling of it.
func (ExecMachine) Getwd() string {
	cwd, err := syscall.Getwd()
	if err != nil {
		return ""
	}
	return cwd
}
