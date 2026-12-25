package skills

import (
	"errors"
	"fmt"
	"strings"
)

// Command is what the person asked for.
type Command struct {
	Name          string
	Root          string
	Only          string
	Force         bool
	Copy          bool
	AllowSelfDrop bool
	DryRun        bool
	Help          bool
}

// Commands of skills-lock.
const (
	Dump      = "dump"
	Restore   = "restore"
	Place     = "place"
	Update    = "update"
	Check     = "check"
	RexSetup  = "rex-setup"
	RexStatus = "rex-status"
	RexRemove = "rex-remove"
)

func known(name string) bool {
	switch name {
	case Dump, Restore, Place, Update, Check, RexSetup, RexStatus, RexRemove:
		return true
	}
	return false
}

// ParseArguments reads the command line.
func ParseArguments(args []string) (Command, error) {
	command := Command{Root: "."}
	flags := map[string]*bool{
		"--force": &command.Force, "--copy": &command.Copy, "--dry-run": &command.DryRun,
		"--allow-self-drop": &command.AllowSelfDrop, "--help": &command.Help, "-h": &command.Help,
	}
	values := map[string]*string{"--root": &command.Root, "--only": &command.Only}
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		if flag := flags[args[i]]; flag != nil {
			*flag = true
			continue
		}
		if target := values[name]; target != nil {
			if !inline {
				i++
				if i == len(args) {
					return Command{}, errors.New(name + " needs a value")
				}
				value = args[i]
			}
			if value == "" {
				return Command{}, errors.New(name + " needs a value")
			}
			*target = value
			continue
		}
		if command.Name != "" || !known(args[i]) {
			return Command{}, fmt.Errorf("unknown argument %q", args[i])
		}
		command.Name = args[i]
	}
	return command, command.valid()
}

// Rex says whether the command goes to Rex's own CLI.
func (c Command) Rex() bool { return strings.HasPrefix(c.Name, "rex-") }

// One says whether the command is about one declared skill.
func (c Command) One() bool { return c.Only != "" }

func (c Command) valid() error {
	switch {
	case c.Help:
		return nil
	case c.Name == "":
		return errors.New("name a command")
	case c.DryRun && c.Name != RexSetup && c.Name != RexRemove:
		return errors.New("--dry-run works with rex-setup or rex-remove only")
	case c.Rex() && (c.Force || c.Copy || c.One() || c.AllowSelfDrop):
		return errors.New("skill lock flags do not apply to Rex")
	case c.One() && c.Name != Update:
		return errors.New("--only works with update only")
	}
	return nil
}

// RexArguments are what to pass to Rex's own CLI.
func (c Command) RexArguments() []string {
	arguments := []string{"skill", strings.TrimPrefix(c.Name, "rex-")}
	if c.DryRun {
		arguments = append(arguments, "--dry-run")
	}
	return arguments
}

// RexCommands are the names Rex's CLI may have on a system, best first. The
// app for macOS keeps it inside, and puts it on PATH at the first login only.
func RexCommands(system string) []string {
	if system == "darwin" {
		return []string{"rex", "/Applications/Rex.app/Contents/Helpers/Rex Server.rex/Contents/MacOS/rex"}
	}
	return []string{"rex"}
}

// Rehearsal is the environment for a child when a run is pointed at another
// home: that home, and none of the variables that would lead an agent's tool
// back to the real homes. Windows takes the home from USERPROFILE.
func Rehearsal(environment []string, home string) []string {
	if home == "" {
		return environment
	}
	kept := []string{"HOME=" + home, "USERPROFILE=" + home}
	for _, pair := range environment {
		name, _, _ := strings.Cut(pair, "=")
		if !leadsHome(strings.ToUpper(name)) {
			kept = append(kept, pair)
		}
	}
	return kept
}

func leadsHome(name string) bool {
	for _, prefix := range []string{"CLAUDE_CONFIG_DIR", "XDG_", "CODEX_HOME", "GEMINI_"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return name == "HOME" || name == "USERPROFILE"
}
