package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/npmrogue"
	"github.com/hironow/dotfiles/tools/doctor/internal/pythonretired"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// rogues are the npm copies found below the folder of the node versions, or
// the reason why nobody could look.
type rogues struct {
	installs string
	copies   []npmrogue.Copy
	problem  string
}

func (r rogues) sweep() machine.Sweep { return npmrogue.Sweep(r.copies, r.problem) }

// npmRogue looks through every node version of mise. Without mise there is
// none.
func (d *doctor) npmRogue() rogues {
	if !d.has("mise") {
		return rogues{}
	}
	where := d.run("mise", "where", "node")
	if where.ExitCode != 0 {
		return rogues{problem: "mise where node: " + saidOnFailure(where)}
	}
	installs, err := npmrogue.NodeInstalls(where.Stdout)
	if err != nil {
		return rogues{problem: err.Error()}
	}
	nodes, err := d.files.ListDir(installs)
	if err != nil {
		return rogues{problem: err.Error()}
	}
	found := rogues{installs: installs}
	for _, candidate := range npmrogue.Candidates(nodes) {
		for _, folder := range candidate.Folders() {
			if exists(d.files, path.Join(installs, folder)) {
				found.copies = append(found.copies, candidate)
				break
			}
		}
	}
	return found
}

// pythonRetired asks every tool that may have brought a retired copy.
func (d *doctor) pythonRetired() pythonretired.Found {
	facts := pythonretired.Facts{
		Uv:     d.answer("uv", "tool", "dir"),
		Brew:   d.answer("brew", "list", "--formula", "-1"),
		Mise:   d.answer("mise", "ls", "--json"),
		VSCode: d.answer("code", "--list-extensions"),
	}
	facts.UvTools = d.names(firstLine(facts.Uv.Text))
	for _, name := range pythonretired.Executables() {
		where, err := d.commands.Look(name)
		if err != nil {
			continue
		}
		target, err := d.files.Target(where)
		if err != nil {
			target = where
		}
		facts.Executables = append(facts.Executables,
			pythonretired.Executable{Name: name, Path: where, Target: filepath.ToSlash(target)})
	}
	return pythonretired.Find(facts)
}

func (d *doctor) answer(tool string, args ...string) pythonretired.Answer {
	if !d.has(tool) {
		return pythonretired.Answer{}
	}
	out := d.run(tool, args...)
	if out.ExitCode != 0 {
		return pythonretired.Answer{Asked: true, Problem: saidOnFailure(out)}
	}
	return pythonretired.Answer{Asked: true, Text: out.Stdout}
}

// saidOnFailure is what a tool that failed said about it. Its error comes
// before what it had already printed.
func saidOnFailure(out port.Output) string {
	return fmt.Sprintf("exit %d: %s", out.ExitCode, firstLine(out.Stderr+"\n"+out.Stdout))
}

// pruner removes what a check of doctor found. Only a person starts it, with
// one of the two prune recipes.
type pruner struct {
	*doctor
	removal  port.Removal
	terminal port.Terminal
	environ  []string
	out      io.Writer
}

func (p pruner) say(format string, values ...any) { fmt.Fprintf(p.out, format+"\n", values...) }

// npmGlobals removes the npm copies of the CLIs that mise manages. A copy
// that is still there fails the run, after every other one was tried.
func (p pruner) npmGlobals() int {
	found := p.npmRogue()
	if found.problem != "" {
		p.say("nothing was removed: %s", found.problem)
		return 1
	}
	remaining := 0
	for _, rogue := range found.copies {
		if err := p.removeCopy(found.installs, rogue); err != nil {
			remaining++
			p.say("could NOT remove %s from node %s (%v) -- close it and run this again", rogue.Package, rogue.Node, err)
			continue
		}
		p.say("removed %s from node %s", rogue.Package, rogue.Node)
	}
	if len(found.copies) > 0 {
		if out := p.run("mise", "reshim"); out.ExitCode != 0 {
			p.say("run `mise reshim` by hand: %s", saidOnFailure(out))
		}
	}
	p.say("rogue npm globals: %d removed, %d still there", len(found.copies)-remaining, remaining)
	return min(remaining, 1)
}

func (p pruner) removeCopy(installs string, rogue npmrogue.Copy) error {
	var failed error
	for _, folder := range rogue.Folders() {
		failed = errors.Join(failed, p.removal.Remove(path.Join(installs, folder)))
		scope := path.Join(installs, path.Dir(folder))
		for _, name := range p.names(scope) {
			if rogue.IsLeftover(name) {
				// It shadows nothing, so one in use may stay.
				_ = p.removal.Remove(path.Join(scope, name))
			}
		}
		// Another package of the same scope keeps the folder.
		_ = p.removal.RemoveEmpty(scope)
	}
	for _, starter := range rogue.Starters() {
		failed = errors.Join(failed, p.removal.Remove(path.Join(installs, starter)))
	}
	return failed
}

// pythonTools removes the retired Python tools with what brought them.
func (p pruner) pythonTools() int {
	found := p.pythonRetired()
	for _, problem := range found.Unanswered {
		p.say("not looked at: %s", problem)
	}
	remaining := len(found.Unanswered)
	for _, artefact := range found.Artefacts {
		removal := artefact.Removal()
		switch {
		case artefact.Path != "" && !exists(p.files, artefact.Path) && removal.Left != "":
			p.say("gone %s", artefact)
		case removal.Left != "":
			p.say("left %s (%s)", artefact, removal.Left)
		default:
			if err := p.carryOut(removal); err != nil {
				remaining++
				p.say("could NOT remove %s: %v", artefact, err)
				continue
			}
			p.say("removed %s", artefact)
		}
	}
	if len(found.Artefacts) == 0 {
		p.say("no retired Python tool was found")
	}
	return min(remaining, 1)
}

func (p pruner) carryOut(removal pythonretired.Removal) error {
	if len(removal.Command) > 0 {
		code, err := p.terminal.Attach(context.Background(), p.environ, removal.Command...)
		if err == nil && code != 0 {
			err = fmt.Errorf("exit %d", code)
		}
		return err
	}
	var failed error
	for _, name := range removal.Paths {
		failed = errors.Join(failed, p.removal.Remove(name))
	}
	return failed
}
