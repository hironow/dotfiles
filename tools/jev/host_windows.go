//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
)

// Replace starts the host and waits for it. Windows has no way to replace a
// running process, so this one stays as the parent until the host is done.
//
// The console sends Ctrl-C to every process attached to it, so the host hears
// it directly. This process ignores it and waits, because the shell must not
// get its prompt back before the host has finished.
func (host) Replace(command []string, env map[string]string) (int, error) {
	program, batch, err := resolveProgram(command[0])
	if err != nil {
		return 1, err
	}
	runner := exec.Command(program, command[1:]...)
	if batch {
		line, err := batchCommandLine(program, command[1:])
		if err != nil {
			return 1, err
		}
		runner.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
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

// resolveProgram finds the real program behind a shim. mise and npm install
// `claude` and `pi` as `.cmd` files, and everything a batch file receives is
// read again by cmd.exe, so the native executable is always preferred.
func resolveProgram(name string) (string, bool, error) {
	resolved, err := exec.LookPath(name)
	if err != nil {
		return "", false, err
	}
	extension := strings.ToLower(filepath.Ext(resolved))
	if extension != ".cmd" && extension != ".bat" {
		return resolved, false, nil
	}
	native := strings.TrimSuffix(resolved, filepath.Ext(resolved)) + ".exe"
	if info, err := os.Stat(native); err == nil && info.Mode().IsRegular() {
		return native, false, nil
	}
	return resolved, true, nil
}

// cmdSpecial are the characters cmd.exe reads as instructions rather than as
// text, even inside quotes.
const cmdSpecial = "%!^\"<>&|()\r\n"

// batchCommandLine builds the command line for a batch shim itself, because Go
// quotes for CommandLineToArgvW and cmd.exe reads it back by another set of
// rules.
//
// An argument holding a character cmd.exe acts on cannot be passed through a
// shim without changing what it says, or worse, running part of it. Rather
// than send a mangled prompt, this refuses and says what to do.
func batchCommandLine(program string, args []string) (string, error) {
	parts := []string{quoteForCmd(program)}
	for _, arg := range args {
		if strings.ContainsAny(arg, cmdSpecial) {
			return "", fmt.Errorf(
				"%s is a .cmd shim, and the text holds a character cmd.exe would act on (one of %q). "+
					"Install the native program, or run it directly and paste the text",
				filepath.Base(program), cmdSpecial)
		}
		parts = append(parts, quoteForCmd(arg))
	}
	return strings.Join(parts, " "), nil
}

func quoteForCmd(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t") {
		return arg
	}
	return `"` + arg + `"`
}
