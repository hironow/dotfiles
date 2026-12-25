// Package homeswitch carries out the switch of one home on a disk, and
// finishes the ones that an earlier run left. switchjournal says what to do;
// this package does it and tells what happened.
package homeswitch

import (
	"errors"
	"fmt"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

// Disk is the files and links of the wiring. Each change replaces the old
// value in one step, and has reached the disk when its call returns.
type Disk interface {
	// Entry says what is at path, and where a symlink points as it is written.
	Entry(path string) (entry switchjournal.Entry, target string, err error)
	// Read is a whole file, and nil when there is none.
	Read(path string) ([]byte, error)
	// Names are the names in a directory, and none when it is not there.
	Names(directory string) ([]string, error)
	// Replace writes a whole file, and makes the directories it needs.
	Replace(path string, data []byte) error
	// Link points the symlink at path at target, whatever target names.
	Link(path, target string) error
	// Remove takes a file away.
	Remove(path string) error
}

// Releases is the releases that the links name.
type Releases interface {
	// Switch points a home's link at a release, and at nothing else.
	Switch(home, release string) error
	// Linked is the release that a home's link names.
	Linked(home string) (switchjournal.Release, error)
	// SelfTest runs a home's release through its link.
	SelfTest(home string) error
}

// Switcher switches the homes of one machine. Its caller holds the switch
// lock for as long as it uses one.
type Switcher struct {
	Place    switchjournal.Place
	Disk     Disk
	Releases Releases
}

// Look is a home as it is now. file is its registration file.
func (s Switcher) Look(home, file string) (switchjournal.Seen, error) {
	var seen switchjournal.Seen
	var linkErr, fileErr, markErr error
	seen.Link, seen.Target, linkErr = s.Disk.Entry(s.Place.Link(home))
	seen.File, fileErr = s.Disk.Read(file)
	seen.Mark, _, markErr = s.Disk.Entry(s.Place.Mark(home))
	journal, _, journalErr := s.Disk.Entry(s.Place.Journal(home))
	seen.Journal = journal != switchjournal.Nothing
	return seen, errors.Join(linkErr, fileErr, markErr, journalErr)
}

// Run carries out a switch to its end.
func (s Switcher) Run(change switchjournal.Switch) switchjournal.Result {
	for {
		if how, over := change.Over(); over {
			return how
		}
		seen, err := s.Look(change.Home())
		if err != nil {
			change = change.Failed(err.Error())
			continue
		}
		step, next := change.Next(seen)
		change = next
		if err := s.carryOut(step); err != nil {
			change = change.Failed(err.Error())
		}
	}
}

func (s Switcher) carryOut(step switchjournal.Step) error {
	journal := step.Journal
	switch step.Do {
	case switchjournal.Write:
		return s.Disk.Replace(s.Place.Journal(journal.Home), journal.Bytes())
	case switchjournal.SwitchLink:
		return s.Releases.Switch(journal.Home, step.Target)
	case switchjournal.PutLinkBack:
		return s.Disk.Link(journal.Link.Path, step.Target)
	case switchjournal.WriteFile:
		return s.Disk.Replace(journal.File.Path, step.File)
	case switchjournal.SetMark:
		if step.Marked {
			return s.Disk.Replace(journal.Mark.Path, []byte{})
		}
		return s.Disk.Remove(journal.Mark.Path)
	case switchjournal.CheckRelease:
		linked, err := s.Releases.Linked(journal.Home)
		if err != nil {
			return fmt.Errorf("release: %w", err)
		}
		return journal.Release.Check(linked)
	case switchjournal.SelfTest:
		return s.Releases.SelfTest(journal.Home)
	case switchjournal.Remove:
		return s.removeJournal(journal)
	case switchjournal.Finish:
	}
	return nil
}

// removeJournal ends a switch. A removal that failed may have taken the file
// and not reached the disk, so the journal is written again: until the switch
// is over, the next run has to find it.
func (s Switcher) removeJournal(journal switchjournal.Journal) error {
	path := s.Place.Journal(journal.Home)
	err := s.Disk.Remove(path)
	if err != nil {
		err = errors.Join(err, s.Disk.Replace(path, journal.Bytes()))
	}
	return err
}

// Recovered is a switch that an earlier run left, and how it ended.
type Recovered struct {
	Home string
	switchjournal.Result
}

// Recover finishes or takes back every switch that an earlier run left, in
// the order of the homes' names. It stops at the first one that a person has
// to look at.
func (s Switcher) Recover() ([]Recovered, error) {
	names, err := s.Disk.Names(s.Place.State)
	if err != nil {
		return nil, err
	}
	var all []Recovered
	for _, name := range names {
		home := switchjournal.HomeOf(name)
		if home == "" {
			continue
		}
		journal, err := s.Disk.Read(s.Place.Journal(home))
		if err != nil {
			return all, err
		}
		how := s.Run(s.Place.Recovery(home, journal))
		all = append(all, Recovered{home, how})
		if how.Status == switchjournal.Stopped {
			break
		}
	}
	return all, nil
}
