//go:build ignore

// File-mode compatibility entry for go run tools/mise-versions/main.go.
// The module binary (go build .) does not contain or need this launcher.
package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

func main() { os.Exit(launch()) }
func launch() int {
	_, source, _, ok := runtime.Caller(0)
	if !ok || !filepath.IsAbs(source) {
		fmt.Fprintln(os.Stderr, "mise-versions: cannot locate module; build or run it in module mode")
		return 1
	}
	dir, err := os.MkdirTemp("", "mise-versions-filemode-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer os.RemoveAll(dir)
	exe := ""
	if runtime.GOOS == "windows" {
		exe = ".exe"
	}
	bin := filepath.Join(dir, "mise-versions"+exe)
	build := exec.Command(filepath.Join(runtime.GOROOT(), "bin", "go"+exe), "-C", filepath.Dir(source), "build", "-o", bin, ".")
	build.Stdout, build.Stderr = os.Stdout, os.Stderr
	if err := build.Run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	cmd := exec.Command(bin, os.Args[1:]...)
	// just runs recipes at the justfile; keep explicit relative roots caller-relative.
	cmd.Dir = os.Getenv("DOTFILES_CLI_CWD")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return exit.ExitCode()
		}
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}
