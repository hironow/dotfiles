package releasestore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

// Store is the releases of this machine, and each home's link to one.
type Store struct {
	root, state string
	progress    io.Writer
}

// Open is the store in this user's own directories. progress gets what a
// long step says while it runs.
func Open(progress io.Writer) (Store, error) {
	root, err := dataRoot()
	if err != nil {
		return Store{}, err
	}
	state, err := switchState()
	return Store{root, state, progress}, err
}

// Place is where the store keeps what a switch changes.
func (s Store) Place() switchjournal.Place {
	return switchjournal.Place{OS: runtime.GOOS, Binary: linkName(), Data: s.root, State: s.state}
}

// Lock takes the switch lock, which sync, install, uninstall and gc share.
// It gives the lock up when the run ends, killed or not.
func (s Store) Lock() (release func(), err error) {
	lock, err := takeSwitchLock(systemDisk{}, s.state, os.Args)
	if err != nil {
		return nil, err
	}
	return lock.release, nil
}

// Publish builds this checkout's release, unless it is there, and checks it.
func (s Store) Publish() (switchjournal.Release, error) {
	plan, err := prepareRelease(hostTarget())
	if err != nil {
		return switchjournal.Release{}, fmt.Errorf("release: %w", err)
	}
	path, err := plan.build(filepath.Join(s.root, "releases"), s.progress)
	if err != nil {
		return switchjournal.Release{}, fmt.Errorf("release build: %w", err)
	}
	if _, err := checkRelease([]string{path}); err != nil {
		return switchjournal.Release{}, fmt.Errorf("release check: %w", err)
	}
	return s.release(path)
}

// Published is this checkout's release, when an earlier run published it. It
// builds nothing and does not check the release again.
func (s Store) Published() (switchjournal.Release, error) {
	plan, err := prepareRelease(hostTarget())
	if err != nil {
		return switchjournal.Release{}, fmt.Errorf("release: %w", err)
	}
	release, err := s.release(filepath.Join(s.root, "releases", plan.id, linkName()))
	if errors.Is(err, fs.ErrNotExist) {
		return switchjournal.Release{}, fmt.Errorf("unknown: release %s is not built; build and check wait for sync", plan.id)
	}
	return release, err
}

// release reads the release that path is, or points at.
func (s Store) release(path string) (switchjournal.Release, error) {
	path, err := filepath.EvalSymlinks(path)
	if err != nil {
		return switchjournal.Release{}, err
	}
	if err := isRelease(s.root, path); err != nil {
		return switchjournal.Release{}, err
	}
	digest, err := fileSHA256(path)
	return switchjournal.Release{Path: path, ID: filepath.Base(filepath.Dir(path)), SHA256: digest}, err
}

// Switch points a home's link at a release, and at nothing else.
func (s Store) Switch(home, release string) error {
	_, err := switchLink(systemDisk{}, s.root, home, release)
	return err
}

// Linked is the release that a home's link names.
func (s Store) Linked(home string) (switchjournal.Release, error) {
	return s.release(s.Place().Link(home))
}

const selfTestLimit = 30 * time.Second

// SelfTest runs a home's release through its link, as its harness does.
func (s Store) SelfTest(home string) error {
	ctx, cancel := context.WithTimeout(context.Background(), selfTestLimit)
	defer cancel()
	// Audited: the program is the home's own stable link, which the caller
	// has just checked against its release, with one fixed argument.
	// nosemgrep: dangerous-exec-command, go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	out, err := exec.CommandContext(ctx, s.Place().Link(home), "selftest").CombinedOutput() //nolint:gosec // G204: audited above
	if err != nil {
		return fmt.Errorf("selftest: %w: %s", errors.Join(err, ctx.Err()), out)
	}
	return nil
}

// Hold keeps the releases as they are until release is called, because no
// build runs meanwhile, and names what is in their directory.
func (s Store) Hold() (names []string, release func(), err error) {
	releases := filepath.Join(s.root, "releases")
	resolved, err := filepath.EvalSymlinks(releases)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, func() {}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	root, err := filepath.EvalSymlinks(s.root)
	if err != nil {
		return nil, nil, err
	}
	// Under a releases directory that is a link, no home's link would name a
	// release in it, so every release would look unused.
	if resolved != filepath.Join(root, "releases") {
		return nil, nil, fmt.Errorf("%s is a link; gc works only on the releases directory that a build makes", releases)
	}
	lock, err := lockReleases(releases, s.progress)
	if err != nil {
		return nil, nil, err
	}
	names, err = directories(releases)
	if err != nil {
		lock.release()
		return nil, nil, err
	}
	return names, lock.release, nil
}

// directories are the names of the directories in a directory, and never of
// a symlink to one.
func directories(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	return names, err
}

// ErrRunning says that a release was kept, whole, because a program runs it.
var ErrRunning = errors.New("a program is running it")

// Delete deletes a release, for a caller that holds the releases. The binary
// goes first: Windows refuses that while it runs.
func (s Store) Delete(id string) error {
	directory := filepath.Join(s.root, "releases", id)
	err := os.Remove(filepath.Join(directory, linkName()))
	if errors.Is(err, fs.ErrPermission) {
		return fmt.Errorf("%w: %w", ErrRunning, err)
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.RemoveAll(directory); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(directory))
}

// Links are where every home's link points: as it is written, and with every
// symlink on the way followed.
func (s Store) Links() ([]string, error) {
	current := filepath.Join(s.root, "current")
	homes, err := directories(current)
	if err != nil {
		return nil, err
	}
	var targets []string
	for _, home := range homes {
		link := filepath.Join(current, home, linkName())
		target, err := os.Readlink(link)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		targets = append(targets, target)
		resolved, err := filepath.EvalSymlinks(link)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		targets = append(targets, resolved)
	}
	return targets, nil
}
