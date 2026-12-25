// Package system holds the real adapters of the ports: this machine's tools
// and this machine's files. The binaries of this module share them.
package system

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// Commands is the real machine: it looks tools up on PATH and runs them.
type Commands struct{}

func (Commands) Look(name string) (string, error) {
	return exec.LookPath(name)
}

func (Commands) Run(ctx context.Context, name string, args ...string) (port.Output, error) {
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

// Files reads this machine's files. doctor never writes through it.
type Files struct{}

func (Files) ReadFile(path string) ([]byte, error) {
	return os.ReadFile(path) //nolint:gosec // G304: doctor reads the paths its checks name.
}

func (Files) Stat(path string) (port.FileInfo, error) {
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

func (Files) Target(path string) (string, error) { return filepath.EvalSymlinks(path) }

func (Files) Glob(folder, pattern string) ([]string, error) {
	return fs.Glob(os.DirFS(folder), pattern)
}

func (Files) ListDir(path string) ([]string, error) {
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
