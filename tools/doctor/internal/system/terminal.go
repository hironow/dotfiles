package system

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

// Terminal is the person's own terminal.
type Terminal struct{}

func (Terminal) Attach(ctx context.Context, env []string, command ...string) (int, error) {
	cmd := exec.CommandContext(ctx, command[0], command[1:]...) //nolint:gosec // G204: the core builds every command.
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		// The tool ran and failed: that is an answer, not an error.
		return exit.ExitCode(), nil
	}
	return 0, err
}
