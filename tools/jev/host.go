package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// host runs other programs.
type host struct{}

// outputGrace is how long a program's output is still read after the program
// has ended or was stopped. A process it left behind may hold that output open
// for as long as it likes, and must not hold up the launch.
const outputGrace = 2 * time.Second

// Look resolves a program on PATH. exec.LookPath never searches the current
// directory, so an executable left in a checkout cannot win over the installed
// one.
func (host) Look(name string) (string, bool) {
	path, err := exec.LookPath(name)
	if err != nil {
		return "", false
	}
	return path, true
}

// Run runs a program to completion.
func (h host) Run(command []string, env map[string]string, stdin string, timeout time.Duration) (Result, error) {
	return h.RunIn("", command, env, stdin, timeout)
}

// RunIn runs a program in a directory of its own. A program that has not
// finished by the deadline is stopped, and that is an error.
func (host) RunIn(dir string, command []string, env map[string]string, stdin string, timeout time.Duration) (Result, error) {
	ctx, cancel := deadline(timeout)
	defer cancel()
	runner, err := programCommand(ctx, command)
	if err != nil {
		return Result{Code: -1}, err
	}
	runner.Env = environSlice(env)
	runner.Dir = dir
	runner.Stdin = strings.NewReader(stdin)
	runner.WaitDelay = outputGrace
	var out, errs bytes.Buffer
	runner.Stdout = &out
	runner.Stderr = &errs
	err = runner.Run()
	result := Result{Code: runner.ProcessState.ExitCode(), Stdout: out.String(), Stderr: errs.String()}
	if err != nil && errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return result, fmt.Errorf("it did not finish within %v and was stopped", timeout)
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) || errors.Is(err, exec.ErrWaitDelay) {
		return result, nil
	}
	return result, err
}

// deadline is a context that ends after the timeout, or never for a timeout of
// zero.
func deadline(timeout time.Duration) (context.Context, context.CancelFunc) {
	if timeout == 0 {
		return context.WithCancel(context.Background())
	}
	return context.WithTimeout(context.Background(), timeout)
}

// environSlice turns the environment back into what exec wants. The order is
// fixed so that two runs of the same command look the same.
func environSlice(env map[string]string) []string {
	entries := make([]string, 0, len(env))
	for name, value := range env {
		entries = append(entries, name+"="+value)
	}
	sort.Strings(entries)
	return entries
}
