package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"runtime"
	"sort"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// osCommands is the real machine: it looks tools up on PATH and runs them.
type osCommands struct{}

func (osCommands) Look(name string) (string, error) {
	return exec.LookPath(name)
}

func (osCommands) Run(ctx context.Context, name string, args ...string) (port.Output, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := port.Output{Stdout: stdout.String(), Stderr: stderr.String()}
	var exitErr *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &exitErr):
		// The tool ran and failed: that is an answer, not an error.
		out.ExitCode = exitErr.ExitCode()
	default:
		return port.Output{}, err
	}
	return out, nil
}

// osFiles reads this machine's files. doctor never writes through it.
type osFiles struct{}

func (osFiles) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path) //nolint:gosec // G304: doctor reads the paths its checks name.
}

func (osFiles) Stat(path string) (port.FileInfo, error) {
	info, err := os.Stat(path)
	if errors.Is(err, os.ErrNotExist) {
		return port.FileInfo{}, nil
	}
	if err != nil {
		return port.FileInfo{}, err
	}
	return port.FileInfo{
		Exists:     true,
		IsDir:      info.IsDir(),
		Executable: !info.IsDir() && (runtime.GOOS == "windows" || info.Mode()&0o111 != 0),
		Size:       info.Size(),
	}, nil
}

func (osFiles) ListDir(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	sort.Strings(names)
	return names, nil
}

// exists says whether a path is there at all. A path that cannot be read is
// treated as absent, exactly as the shell's `[ -e ]` does.
func exists(files port.Files, path string) bool {
	info, err := files.Stat(path)
	return err == nil && info.Exists
}

// executable says whether a built tool is there and may be started.
func executable(files port.Files, path string) bool {
	info, err := files.Stat(path)
	return err == nil && info.Executable
}
