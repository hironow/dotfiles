package fake

import (
	"context"
	"fmt"
	"slices"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// HookCall is one start of a hook.
type HookCall struct {
	// Folder is where it runs, and State where it may keep what it writes.
	Folder, State string
	Input         []byte
	Args          []string
}

// Hooks is a machine with only the programs put in.
type Hooks struct {
	programs map[string]func(HookCall) port.Output
	folders  map[string]bool
	made     int
	// Full is why no folder can be made, or nothing.
	Full error
}

func NewHooks() *Hooks {
	return &Hooks{programs: map[string]func(HookCall) port.Output{}, folders: map[string]bool{}}
}

// Install puts a program at a path.
func (h *Hooks) Install(program string, run func(HookCall) port.Output) { h.programs[program] = run }

// Folders are the scratch folders that are still there.
func (h *Hooks) Folders() int { return len(h.folders) }

func (h *Hooks) Scratch() (string, func(), error) {
	if h.Full != nil {
		return "", nil, h.Full
	}
	h.made++
	folder := fmt.Sprintf("/scratch/%d", h.made)
	h.folders[folder] = true
	return folder, func() { delete(h.folders, folder) }, nil
}

func (h *Hooks) Ask(ctx context.Context, folder string, input []byte, program string, args ...string) (port.Output, error) {
	run, found := h.programs[program]
	switch {
	case ctx.Err() != nil:
		return port.Output{}, fmt.Errorf("no answer in time: %w", ctx.Err())
	case !h.folders[folder]:
		return port.Output{}, fmt.Errorf("%s: no such folder", folder)
	case !found:
		return port.Output{}, fmt.Errorf("%s: no such file", program)
	}
	return run(HookCall{Folder: folder, State: folder, Input: input, Args: slices.Clone(args)}), nil
}
