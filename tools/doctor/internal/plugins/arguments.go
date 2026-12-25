package plugins

import (
	"errors"
	"fmt"
	"strings"
)

// Commands of agent-plugins.
const (
	ClaudePlugins   = "claude"
	CodexAgyPlugins = "codex-agy"
	HeadroomMcp     = "headroom-mcp"
	DeclaredMcp     = "mcp"
)

// Command is what the person asked for.
type Command struct {
	Name    string
	Root    string
	Check   bool
	EgmOnly bool
	Help    bool
}

// ParseArguments reads the command line. An argument nobody knows is an
// error: a mistyped --check must not start an install.
func ParseArguments(args []string) (Command, error) {
	command := Command{Root: "."}
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		switch args[i] {
		case "--check":
			command.Check = true
			continue
		case "--egm-only":
			command.EgmOnly = true
			continue
		case "--help", "-h":
			command.Help = true
			continue
		case ClaudePlugins, CodexAgyPlugins, HeadroomMcp, DeclaredMcp:
			if command.Name != "" {
				return Command{}, fmt.Errorf("%s and %s are two commands", command.Name, args[i])
			}
			command.Name = args[i]
			continue
		}
		if name != "--root" {
			return Command{}, fmt.Errorf("unknown argument %q", args[i])
		}
		if !inline && i+1 < len(args) {
			i++
			value = args[i]
		}
		if value == "" {
			return Command{}, errors.New("--root needs a value")
		}
		command.Root = value
	}
	switch {
	case command.Help:
		return command, nil
	case command.Name == "":
		return Command{}, errors.New("name a command")
	case command.EgmOnly && command.Name != ClaudePlugins:
		return Command{}, errors.New("--egm-only works with claude only")
	}
	return command, nil
}
