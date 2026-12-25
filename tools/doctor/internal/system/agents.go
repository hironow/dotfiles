package system

import (
	"context"
	"os/exec"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// AgentCli is the agents' command line tools on this machine.
type AgentCli struct{ Commands }

func (AgentCli) RunIn(ctx context.Context, folder string, env []string, program string, args ...string) (port.Output, error) {
	cmd := exec.CommandContext(ctx, program, args...)
	cmd.Dir = folder
	// No environment at all would mean the one of this run.
	cmd.Env = append([]string{}, env...)
	return finish(ctx, cmd)
}
