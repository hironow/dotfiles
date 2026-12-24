package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// host runs other programs.
type host struct{}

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

// Run runs a program to completion. A program that has not finished by the
// deadline is stopped.
func (h host) Run(command []string, env map[string]string, stdin string, timeout time.Duration) (Result, error) {
	return h.RunIn("", command, env, stdin, timeout)
}

// RunIn runs a program in a directory of its own.
func (host) RunIn(dir string, command []string, env map[string]string, stdin string, timeout time.Duration) (Result, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	runner := exec.CommandContext(ctx, command[0], command[1:]...) //nolint:gosec // G204: this port exists to run the command its caller built.
	runner.Env = environSlice(env)
	runner.Dir = dir
	runner.Stdin = strings.NewReader(stdin)
	var out, errs bytes.Buffer
	runner.Stdout = &out
	runner.Stderr = &errs
	err := runner.Run()
	code := -1
	if runner.ProcessState != nil {
		code = runner.ProcessState.ExitCode()
	}
	result := Result{Code: code, Stdout: out.String(), Stderr: errs.String()}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return result, nil
	}
	if err != nil {
		return result, err
	}
	return result, nil
}

// environSlice turns the environment back into what exec wants. The order is
// fixed so that two runs of the same command look the same.
func environSlice(env map[string]string) []string {
	if env == nil {
		return os.Environ()
	}
	entries := make([]string, 0, len(env))
	for name, value := range env {
		entries = append(entries, name+"="+value)
	}
	sort.Strings(entries)
	return entries
}
