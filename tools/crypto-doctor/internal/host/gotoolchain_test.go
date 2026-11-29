package host

import (
	"debug/buildinfo"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// goName is the file name the Go command has on this OS.
func goName() string {
	if runtime.GOOS == "windows" {
		return "go.exe"
	}
	return "go"
}

// copyAs copies src into a new directory under the name name and returns the
// directory.
func copyAs(t *testing.T, src, name string) string {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, name), b, 0o755); err != nil { //nolint:gosec // G306: the copy must be executable to stand in for go on PATH.
		t.Fatal(err)
	}
	return dir
}

// realGo is the Go command that runs these tests, or a skip when the go on
// PATH is not the Go command itself (a shim).
func realGo(t *testing.T) (path, version string) {
	t.Helper()
	p, err := exec.LookPath("go")
	if err != nil {
		t.Skip("no go on PATH")
	}
	bi, err := buildinfo.ReadFile(p)
	if err != nil || bi.Path != "cmd/go" {
		t.Skip("the go on PATH is a shim or a wrapper")
	}
	return p, bi.GoVersion
}

func TestNoCommandInTheTableRunsGo(t *testing.T) {
	for c, args := range argv {
		if strings.TrimSuffix(filepath.Base(args[0]), ".exe") == "go" {
			t.Errorf("command %d runs go %v: running go writes Go's telemetry counters", c, args[1:])
		}
	}
}

func TestGoToolchainReadsTheVersionOfTheGoCommand(t *testing.T) {
	real, want := realGo(t)
	t.Setenv("PATH", copyAs(t, real, goName()))
	got, err := (OS{HomeDir: t.TempDir()}).GoToolchain()
	if err != nil || got != want || !strings.HasPrefix(got, "go1.") {
		t.Fatalf("GoToolchain() = %q, %v; want %q", got, err, want)
	}
}

func TestGoToolchainFollowsASymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a symlink needs a privilege on Windows")
	}
	real, want := realGo(t)
	dir := t.TempDir()
	if err := os.Symlink(real, filepath.Join(dir, "go")); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if got, err := (OS{HomeDir: t.TempDir()}).GoToolchain(); err != nil || got != want {
		t.Fatalf("GoToolchain() through a symlink = %q, %v; want %q", got, err, want)
	}
}

// A wrapper written in Go (aqua-proxy, golang.org/dl's go1.x.y) carries the
// version of the Go that built it, not the version of the toolchain it runs.
func TestGoToolchainRefusesAGoProgramThatIsNotTheGoCommand(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", copyAs(t, self, goName()))
	if got, err := (OS{HomeDir: t.TempDir()}).GoToolchain(); !errors.Is(err, ErrNotGoCommand) {
		t.Fatalf("a Go program named go = %q, %v; want ErrNotGoCommand", got, err)
	}
}

func TestGoToolchainNeverRunsAScriptNamedGo(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the script is a shell script")
	}
	dir := t.TempDir()
	marker := filepath.Join(t.TempDir(), "ran")
	// PATH holds only dir, so the script makes its marker with the shell
	// alone: an external touch would not be found and would hide a run.
	if err := os.WriteFile(filepath.Join(dir, "go"), []byte("#!/bin/sh\n: > '"+marker+"'\necho go version go1.99.0\n"), 0o755); err != nil { //nolint:gosec // G306: the script must be executable to stand in for a shim.
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	if got, err := (OS{HomeDir: t.TempDir()}).GoToolchain(); !errors.Is(err, ErrNotGoCommand) {
		t.Fatalf("a script named go = %q, %v; want ErrNotGoCommand", got, err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("GoToolchain ran the go on PATH")
	}
}

func TestGoToolchainWithNoGoOnPath(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	if got, err := (OS{HomeDir: t.TempDir()}).GoToolchain(); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no go on PATH = %q, %v; want ErrNotFound", got, err)
	}
}
