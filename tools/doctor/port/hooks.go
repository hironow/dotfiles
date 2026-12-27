package port

import "context"

// Hooks starts what an agent home registers, as the agent would.
type Hooks interface {
	// Scratch makes an empty folder and names it in full. remove takes it
	// away with everything in it.
	Scratch() (folder string, remove func(), err error)
	// Ask starts a program in a folder with this input and returns what it
	// printed. The folder is also where the program keeps its state, so a
	// question is never written into a log of this machine. A program that
	// could not start, or that gave no answer before ctx ended, returns an
	// error.
	Ask(ctx context.Context, folder string, input []byte, program string, args ...string) (Output, error)
}
