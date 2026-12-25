package system

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// hangUp is how long a program that was stopped may keep its output open: a
// launcher can be gone while the program it started is not.
const hangUp = 5 * time.Second

// AgentCli is the agents' command line tools on this machine.
type AgentCli struct{ Commands }

func (AgentCli) RunIn(ctx context.Context, folder string, env []string, program string, args ...string) (port.Output, error) {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir, cmd.WaitDelay = folder, hangUp
	// No environment at all would mean the one of this run.
	cmd.Env = append([]string{}, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if err != nil && ctx.Err() != nil {
		return port.Output{}, fmt.Errorf("no answer in time: %w", ctx.Err())
	}
	out := port.Output{Stdout: stdout.String(), Stderr: stderr.String()}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		// The tool ran and failed: that is an answer, not an error.
		out.ExitCode = exit.ExitCode()
		return out, nil
	}
	return out, err
}
