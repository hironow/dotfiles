package port

import "context"

// AgentCli runs the command line tools of the agents. A run gets a folder and
// a whole environment, so that it touches one home and nothing of the folder
// or the home in which this run was started. It has no input: a tool that
// asks a question gets no answer and ends.
type AgentCli interface {
	// Look reports the full path of a tool, as Commands does.
	Look(name string) (string, error)
	// RunIn runs a program and returns what it printed. A program that could
	// not start, or that gave no answer before ctx ended, returns an error.
	RunIn(ctx context.Context, folder string, env []string, program string, args ...string) (Output, error)
}
