package main

import (
	"path/filepath"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/folders"
)

// steps is the way of a folder from its place to nothing. Both sweeps take it.
type steps struct {
	say func(format string, args ...any)
	// mayGoOn checks for a job. If the sweep has to stop, it says so.
	mayGoOn func(before string) bool
}

// clearTrash deletes what an interrupted sweep left in a tree. It returns
// false when a job, or a doubt, stopped it.
func (s steps) clearTrash(tree *folders.Tree) bool {
	if !tree.HasTrash() {
		return true
	}
	if !s.mayGoOn(filepath.Join(tree.Path(), cleanup.Trash)) {
		return false
	}
	if err := tree.ClearTrash(); err != nil {
		s.say("not cleared: %v", err)
		return true
	}
	s.say("cleared: %s", filepath.Join(tree.Path(), cleanup.Trash))
	return true
}

// remove retires folders and deletes them when a second check finds no job
// either. A job that started in between gets them back. It names those that
// are gone, and returns false when a job, or a doubt, stopped it.
func (s steps) remove(tree *folders.Tree, label string, names []string) (gone []string, goOn bool) {
	if !tree.Any(names) {
		return nil, true
	}
	if !s.mayGoOn(label) {
		return nil, false
	}
	retired, err := tree.Retire(names)
	if err != nil {
		s.say("skipped (in use, or a link): %s: %v", label, err)
	}
	if len(retired.Moved()) == 0 {
		return nil, true
	}
	if !s.mayGoOn(label) {
		for _, name := range retired.PutBack() {
			s.say("%s was made again; the old one waits in %s for the next sweep", filepath.Join(tree.Path(), filepath.FromSlash(name)), cleanup.Trash)
		}
		return nil, false
	}
	if err := retired.Delete(); err != nil {
		s.say("not all deleted, the next sweep goes on: %s: %v", label, err)
		return nil, true
	}
	return retired.Moved(), true
}
