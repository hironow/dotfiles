package system

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// Hooks starts the hooks of the agent homes of this machine.
type Hooks struct{}

func (Hooks) Scratch() (string, func(), error) {
	base, err := filepath.Abs(os.TempDir())
	if err != nil {
		return "", nil, err
	}
	folder, err := os.MkdirTemp(base, "doctor-guards-")
	if err != nil {
		return "", nil, err
	}
	return folder, func() { _ = os.RemoveAll(folder) }, nil
}

func (Hooks) Ask(ctx context.Context, folder string, input []byte, program string, args ...string) (port.Output, error) {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = folder
	cmd.Stdin = bytes.NewReader(input)
	// agent-hook keeps its log below this folder on every system.
	cmd.Env = append(os.Environ(), "XDG_STATE_HOME="+folder)
	return finish(ctx, cmd)
}
