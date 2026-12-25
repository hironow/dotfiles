// Package fake holds working in-memory stand-ins for the ports that homeswitch
// reaches the disk and the releases through. They are not in internal/fake,
// which the hook program's selftest uses: whatever that program imports is an
// input of its release ID, and a change to the wiring must not give every
// machine a new release.
package fake

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

// Disk is a disk in memory, with POSIX paths. Its fields are what is on it.
type Disk struct {
	Files map[string][]byte
	Links map[string]string
	// Others are the paths of what is neither a file nor a link.
	Others map[string]bool
	// Faults are what goes wrong, each once.
	Faults []Fault
	// Done counts the operations so far, also the ones that only read.
	Done int

	off bool
}

// Fault is one thing that goes wrong with one operation.
type Fault struct {
	// At is the operation, counted from 1.
	At int
	// Worked says that the operation took effect all the same.
	Worked bool
	// Off says that the machine goes off with it: every later operation
	// fails, until Restart.
	Off bool
}

// ErrFault is what a faulty operation returns.
var ErrFault = errors.New("the disk failed")

// NewDisk is an empty disk that works.
func NewDisk() *Disk {
	return &Disk{Files: map[string][]byte{}, Links: map[string]string{}, Others: map[string]bool{}}
}

// Copy is another disk with the same on it, that works.
func (d *Disk) Copy() *Disk {
	return &Disk{Files: maps.Clone(d.Files), Links: maps.Clone(d.Links), Others: maps.Clone(d.Others)}
}

// Restart turns the machine on again, and counts from there. faults are what
// goes wrong now.
func (d *Disk) Restart(faults ...Fault) { d.off, d.Done, d.Faults = false, 0, faults }

// Do counts an operation, and does it unless the disk fails first.
func (d *Disk) Do(operation func() error) error {
	d.Done++
	at := slices.IndexFunc(d.Faults, func(f Fault) bool { return f.At == d.Done })
	switch {
	case d.off:
		return ErrFault
	case at < 0:
		return operation()
	}
	fault := d.Faults[at]
	d.off = fault.Off
	if fault.Worked {
		return errors.Join(ErrFault, operation())
	}
	return ErrFault
}

// Entry says what is at a path.
func (d *Disk) Entry(name string) (entry switchjournal.Entry, target string, err error) {
	err = d.Do(func() error {
		link, isLink := d.Links[name]
		_, isFile := d.Files[name]
		switch {
		case isLink:
			entry, target = switchjournal.Symlink, link
		case isFile:
			entry = switchjournal.RegularFile
		case d.Others[name]:
			entry = switchjournal.Other
		}
		return nil
	})
	return entry, target, err
}

// Read is a file, and nil when there is none.
func (d *Disk) Read(name string) (data []byte, err error) {
	err = d.Do(func() error {
		data = d.Files[name]
		return nil
	})
	return data, err
}

// Names are the names in a directory, sorted.
func (d *Disk) Names(directory string) (names []string, err error) {
	err = d.Do(func() error {
		for name := range d.Files {
			if path.Dir(name) == directory {
				names = append(names, path.Base(name))
			}
		}
		slices.Sort(names)
		return nil
	})
	return names, err
}

// Replace writes a whole file.
func (d *Disk) Replace(name string, data []byte) error {
	return d.Do(func() error {
		d.Files[name] = append([]byte{}, data...)
		return nil
	})
}

// Link points a symlink at a target.
func (d *Disk) Link(name, target string) error {
	return d.Do(func() error {
		d.Links[name] = target
		return nil
	})
}

// Remove takes a file away.
func (d *Disk) Remove(name string) error {
	return d.Do(func() error {
		if _, ok := d.Files[name]; !ok {
			return fmt.Errorf("remove %s: not there", name)
		}
		delete(d.Files, name)
		return nil
	})
}
