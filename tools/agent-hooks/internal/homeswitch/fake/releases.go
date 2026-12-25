package fake

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

// Releases is a release store whose links are on a fake Disk. Its operations
// count as the disk's, so they fail and stop with it.
type Releases struct {
	Disk *Disk
	At   switchjournal.Place
	// All are the releases there are, by path.
	All map[string]switchjournal.Release
	// Checkout is the release of this checkout. Publish adds it.
	Checkout switchjournal.Release
	// NoBuild is why this checkout does not build, or nil.
	NoBuild error
	// Broken are the paths of releases whose selftest fails.
	Broken map[string]bool
	// Running are the IDs of releases that a program runs right now.
	Running map[string]error
	// Busy is why the switch lock cannot be had, or nil.
	Busy error
	// Locked says that the switch lock is held, Held that the releases are.
	Locked, Held bool
}

// Place is where the wiring is.
func (r *Releases) Place() switchjournal.Place { return r.At }

// Lock takes the switch lock.
func (r *Releases) Lock() (func(), error) {
	if r.Busy != nil {
		return nil, r.Busy
	}
	r.Locked = true
	return func() { r.Locked = false }, nil
}

// Publish adds the checkout's release.
func (r *Releases) Publish() (switchjournal.Release, error) {
	if r.NoBuild != nil {
		return switchjournal.Release{}, r.NoBuild
	}
	r.All[r.Checkout.Path] = r.Checkout
	return r.Checkout, nil
}

// Published is the checkout's release, when it was published.
func (r *Releases) Published() (switchjournal.Release, error) {
	release, ok := r.All[r.Checkout.Path]
	if !ok {
		return switchjournal.Release{}, fmt.Errorf("unknown: release %s is not built", r.Checkout.ID)
	}
	return release, nil
}

// Switch points a home's link at a release.
func (r *Releases) Switch(home, release string) error {
	if _, ok := r.All[release]; !ok {
		return fmt.Errorf("not a release: %s", release)
	}
	return r.Disk.Link(r.At.Link(home), release)
}

// Linked is the release that a home's link names.
func (r *Releases) Linked(home string) (release switchjournal.Release, err error) {
	err = r.Disk.Do(func() error {
		target := r.Disk.Links[r.At.Link(home)]
		found, ok := r.All[target]
		if !ok {
			return fmt.Errorf("not a release: %q", target)
		}
		release = found
		return nil
	})
	return release, err
}

// SelfTest runs the release that a home's link names.
func (r *Releases) SelfTest(home string) error {
	return r.Disk.Do(func() error {
		if r.Broken[r.Disk.Links[r.At.Link(home)]] {
			return errors.New("selftest: exit status 1")
		}
		return nil
	})
}

// Hold keeps the releases as they are, and names them.
func (r *Releases) Hold() (ids []string, release func(), err error) {
	r.Held = true
	for name := range r.All {
		ids = append(ids, path.Base(path.Dir(name)))
	}
	slices.Sort(ids)
	return ids, func() { r.Held = false }, nil
}

// Delete deletes a release that no program runs.
func (r *Releases) Delete(id string) error {
	if err := r.Running[id]; err != nil {
		return err
	}
	maps.DeleteFunc(r.All, func(name string, _ switchjournal.Release) bool { return path.Base(path.Dir(name)) == id })
	return nil
}

// Links are where the homes' links point.
func (r *Releases) Links() ([]string, error) {
	return slices.Sorted(maps.Values(r.Disk.Links)), nil
}
