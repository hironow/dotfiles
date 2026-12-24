//go:build windows

package main

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
)

// Replace starts the host and waits for it. Windows has no way to replace a
// running process, so this one stays as the parent until the host is done.
//
// The console sends Ctrl-C to every process attached to it, so the host hears
// it directly. This process ignores it and waits, because the shell must not
// get its prompt back before the host has finished.
func (host) Replace(command []string, env map[string]string) (int, error) {
	runner, err := programCommand(context.Background(), command)
	if err != nil {
		return 1, err
	}
	runner.Env = environSlice(env)
	runner.Stdin, runner.Stdout, runner.Stderr = os.Stdin, os.Stdout, os.Stderr
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt)
	defer signal.Stop(stop)
	go func() {
		for range stop { // The host owns the interrupt; this process waits.
		}
	}()
	if err := runner.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode(), nil
		}
		return 1, err
	}
	return runner.ProcessState.ExitCode(), nil
}

// programCommand prepares one program to run. What PATH holds may be a `.cmd`
// shim; then the program behind it is started.
func programCommand(ctx context.Context, command []string) (*exec.Cmd, error) {
	program, err := exec.LookPath(command[0])
	if err != nil {
		return nil, err
	}
	if launch.IsBatchFile(program) {
		if program, err = launch.BehindShim(program, miseWhich(ctx, launch.ShimName(program))); err != nil {
			return nil, err
		}
	}
	return exec.CommandContext(ctx, program, command[1:]...), nil //nolint:gosec // G204: this port exists to run the command its caller built.
}

// miseWhich is where mise keeps this program. Any failure is no answer.
func miseWhich(ctx context.Context, name string) string {
	limited, cancel := context.WithTimeout(ctx, askTimeout)
	defer cancel()
	asking := exec.CommandContext(limited, "mise", "which", name)
	asking.WaitDelay = outputGrace
	answer, err := asking.Output()
	if err != nil {
		return ""
	}
	return string(answer)
}
