// Package system holds the real adapters of the ports: this machine's tools
// and this machine's files. The binaries of this module share them.
package system

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"time"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// Commands is the real machine: it looks tools up on PATH and runs them.
type Commands struct{}

func (Commands) Look(name string) (string, error) {
	return exec.LookPath(name)
}

func (Commands) Run(ctx context.Context, name string, args ...string) (port.Output, error) {
	return finish(ctx, exec.CommandContext(ctx, name, args...))
}

// hangUp is how long a program that ended may keep its output open: a
// launcher can be gone while the program it started is not.
const hangUp = 5 * time.Second

// finish runs a program to its end and returns what it printed.
func finish(ctx context.Context, cmd *exec.Cmd) (port.Output, error) {
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr, cmd.WaitDelay = &stdout, &stderr, hangUp
	err := cmd.Run()
	out := port.Output{Stdout: stdout.String(), Stderr: stderr.String()}
	var exit *exec.ExitError
	switch {
	case err == nil, errors.Is(err, exec.ErrWaitDelay):
		// The program itself ended well. What it left running has its output.
		return out, nil
	case ctx.Err() != nil:
		return port.Output{}, fmt.Errorf("no answer in time: %w", ctx.Err())
	case errors.As(err, &exit):
		// The tool ran and failed: that is an answer, not an error.
		out.ExitCode = exit.ExitCode()
		return out, nil
	}
	return port.Output{}, err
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

// Target follows the junctions of Windows first. EvalSymlinks does not take
// one for a link, and fails for a path that goes through one.
func (Files) Target(path string) (string, error) {
	const most = 255 // as many as EvalSymlinks follows
	for range most {
		next, found := throughJunction(path)
		if !found {
			break
		}
		path = next
	}
	return filepath.EvalSymlinks(path)
}

// throughJunction replaces the last junction in a path by where it leads.
func throughJunction(path string) (next string, found bool) {
	for folder, rest := filepath.Clean(path), ""; ; {
		if info, err := os.Lstat(folder); err == nil && info.Mode()&fs.ModeIrregular != 0 {
			if target, err := os.Readlink(folder); err == nil {
				return filepath.Join(target, rest), true
			}
		}
		parent := filepath.Dir(folder)
		if parent == folder {
			return "", false
		}
		folder, rest = parent, filepath.Join(filepath.Base(folder), rest)
	}
}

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
