package main

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/npmrogue"
	"github.com/hironow/dotfiles/tools/doctor/internal/pythonretired"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// npmRogue looks through every node version of mise. Without mise there is
// none.
func (d *doctor) npmRogue() npmrogue.Found {
	where := d.ask("mise", "where", "node")
	if !where.Found {
		return npmrogue.Found{}
	}
	installs, err := npmrogue.NodeInstalls(where)
	if err != nil {
		return npmrogue.Found{Problem: err.Error()}
	}
	nodes, err := d.nodeVersions(installs)
	if err != nil {
		return npmrogue.Found{Problem: err.Error()}
	}
	there := slices.DeleteFunc(npmrogue.Places(nodes), func(place string) bool {
		return !d.exists(path.Join(installs, place))
	})
	return npmrogue.Found{Installs: installs, Copies: npmrogue.CopiesAt(nodes, there)}
}

// nodeVersions are the node versions in the folder where mise keeps them.
func (d *doctor) nodeVersions(installs string) ([]string, error) {
	names, err := d.files.ListDir(installs)
	if err != nil {
		return nil, err
	}
	nodes := make([]npmrogue.Node, 0, len(names))
	for _, name := range names {
		folder := filepath.ToSlash(d.target(path.Join(installs, name)))
		nodes = append(nodes, npmrogue.Node{Name: name, Folder: folder})
	}
	return npmrogue.Versions(nodes), nil
}

// pythonRetired asks every tool that may have brought a retired copy.
func (d *doctor) pythonRetired() pythonretired.Found {
	facts := pythonretired.Facts{
		Uv:   d.ask("uv", "tool", "dir"),
		Brew: d.ask("brew", "list", "--formula", "-1"),
		Mise: d.ask("mise", "ls", "--json"),
	}
	facts.UvTools = d.names(facts.Uv.Said())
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

// pruner removes what a check of doctor found. Only a person starts it, with
// one of the two prune recipes.
type pruner struct {
	*doctor
	removal  port.Removal
	terminal port.Terminal
	out      io.Writer
}

func (p pruner) say(format string, values ...any) { fmt.Fprintf(p.out, format+"\n", values...) }

// npmGlobals removes the npm copies of the CLIs that mise manages, but none
// that is really outside mise's folder. A copy that is still there fails the
// run, after every other one was tried.
func (p pruner) npmGlobals() int {
	found := p.npmRogue()
	if found.Problem != "" {
		p.say("nothing was removed: %s", found.Problem)
		return 1
	}
	installs := cmp.Or(filepath.ToSlash(p.target(found.Installs)), found.Installs)
	remaining := 0
	for _, rogue := range found.Copies {
		removal := rogue.Removal(installs, p.parts(installs, rogue))
		if removal.Remark != "" {
			remaining++
			p.say("%s", removal.Remark)
			continue
		}
		if err := p.removeCopy(installs, rogue, removal.Names); err != nil {
			remaining++
			p.say("could NOT remove %s from node %s (%v) -- close it and run this again", rogue.Package, rogue.Node, err)
			continue
		}
		p.say("removed %s from node %s", rogue.Package, rogue.Node)
	}
	if len(found.Copies) > 0 {
		p.reshim()
	}
	p.say("rogue npm globals: %d removed, %d still there", len(found.Copies)-remaining, remaining)
	return min(remaining, 1)
}

// reshim takes the shims away that mise made for the removed copies.
func (p pruner) reshim() {
	if answer := p.ask("mise", "reshim"); !answer.Worked() {
		p.say("run `mise reshim` by hand: %s", answer.Failure())
	}
}

// parts ask the disk about every folder and starter that a copy can have.
func (p pruner) parts(installs string, rogue npmrogue.Copy) []npmrogue.Part {
	var parts []npmrogue.Part
	for _, name := range slices.Concat(rogue.Folders(), rogue.Starters()) {
		parts = append(parts, p.part(installs, name))
	}
	return parts
}

// part follows the links on the way to a name, but not the name itself: when
// that is a link, the link is what a prune removes.
func (p pruner) part(installs, name string) npmrogue.Part {
	place := path.Join(installs, name)
	part := npmrogue.Part{Name: name}
	there, err := p.stands(place)
	if err != nil {
		part.Unseen = err.Error()
	}
	folder, err := p.files.Target(path.Dir(place))
	if err != nil {
		part.Unfollowed = err.Error()
	}
	part.There, part.Folder = there, filepath.ToSlash(folder)
	return part
}

// stands says whether something is at a path, be it a link that leads nowhere,
// or why the disk does not tell.
func (p pruner) stands(place string) (bool, error) {
	folder, err := p.files.Stat(path.Dir(place))
	if err != nil || !folder.IsDir {
		return false, err
	}
	names, err := p.files.ListDir(path.Dir(place))
	if err != nil || slices.Contains(names, path.Base(place)) {
		return err == nil, err
	}
	// A disk that takes both cases lists the name in the one it has.
	info, err := p.files.Stat(place)
	return info.Exists, err
}

// direct is a name without a link on the way to it, which a removal refuses.
func (p pruner) direct(installs, name string) string {
	folder := p.target(path.Join(installs, path.Dir(name)))
	return npmrogue.Part{Name: name, Folder: filepath.ToSlash(folder)}.Direct(installs)
}

func (p pruner) removeCopy(installs string, rogue npmrogue.Copy, names []string) error {
	folders := rogue.Folders()
	for i, name := range names {
		if err := p.removal.RemoveBelow(installs, name); err != nil {
			if i > 0 {
				p.say("already removed: %s", strings.Join(names[:i], ", "))
			}
			return err
		}
	}
	for _, folder := range folders {
		scope := path.Dir(folder)
		for _, name := range p.names(path.Join(installs, scope)) {
			if rogue.IsLeftover(name) {
				// It shadows nothing, so one in use may stay.
				_ = p.removal.RemoveBelow(installs, p.direct(installs, path.Join(scope, name)))
			}
		}
		// Another package of the same scope keeps the folder.
		_ = p.removal.RemoveEmptyBelow(installs, p.direct(installs, scope))
	}
	return nil
}

// pythonTools removes the retired Python tools with what brought them.
func (p pruner) pythonTools() int {
	found := p.pythonRetired()
	for _, remark := range found.Remarks() {
		p.say("%s", remark)
	}
	remaining := len(found.Unanswered)
	for _, artefact := range found.Artefacts {
		removal := artefact.Removal(p.exists(artefact.Path))
		if removal.Remark != "" {
			p.say("%s", removal.Remark)
			continue
		}
		if err := p.carryOut(removal); err != nil {
			remaining++
			p.say("could NOT remove %s: %v", artefact, err)
			continue
		}
		p.say("removed %s", artefact)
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
