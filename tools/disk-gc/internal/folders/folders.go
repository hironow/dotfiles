// Package folders deletes folders that a job may open at any moment. A folder
// first leaves its place in one step, whole, for a trash next to it. What is
// deleted there has no path that a job knows (glossary/: retirement).
package folders

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
)

// ErrLink says that a path leads somewhere else. Neither the link nor its
// target is the sweep's to delete.
var ErrLink = errors.New("is a link")

// Tree is an open folder. The sweep reaches what is below it from there, so a
// link that somebody puts on the way cannot lead it outside: a sweep that runs
// as root works in folders that another user can change at any moment. Names
// use "/".
type Tree struct {
	path  string
	root  *os.Root
	owner owner
}

// Open opens a folder. A link is followed only to a folder of its own owner.
func Open(path string) (*Tree, error) {
	named, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	return open(path, ownerOf(named))
}

// Sub opens a folder below the tree, or the one of the same owner that a link
// there leads to.
func (t *Tree) Sub(name string) (*Tree, error) { return open(t.join(name), t.owner) }

func open(path string, by owner) (*Tree, error) {
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, err
	}
	t := &Tree{path: path, root: root}
	info, err := root.Stat(".")
	if err == nil {
		if t.owner = ownerOf(info); !t.owner.same(by) {
			err = fmt.Errorf("%s leads to a folder of another user", path)
		}
	}
	if err != nil {
		t.Close()
		return nil, err
	}
	return t, nil
}

// Close lets go of the folder.
func (t *Tree) Close() { _ = t.root.Close() }

// Path is what the tree was opened with.
func (t *Tree) Path() string { return t.path }

func (t *Tree) join(name string) string { return filepath.Join(t.path, filepath.FromSlash(name)) }

func (t *Tree) look(name string) (cleanup.Place, error) { return placeOf(t.root.Lstat(name)) }

func placeOf(info fs.FileInfo, err error) (cleanup.Place, error) {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return cleanup.Missing, nil
	case err != nil:
		return cleanup.Missing, err
	case info.IsDir():
		return cleanup.Present, nil
	case isLink(info):
		return cleanup.Linked, nil
	default:
		return cleanup.Missing, nil
	}
}

func isLink(info fs.FileInfo) bool { return info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0 }

// Measure adds up what a folder holds. The target of a link inside does not
// count, and what cannot be read is left out.
func Measure(path string) cleanup.Folder {
	place, _ := placeOf(os.Lstat(path))
	found := cleanup.Folder{Place: place}
	if !place.MayRetire() {
		return found
	}
	used := usage{}
	_ = filepath.WalkDir(path, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // a folder that cannot be read is left out of the sum
		}
		info, err := entry.Info()
		if err != nil {
			return nil //nolint:nilerr // the file went away since its folder was read
		}
		found.Bytes += used.of(info)
		if info.Mode().IsRegular() && info.ModTime().After(found.Newest) {
			found.Newest = info.ModTime()
		}
		return nil
	})
	return found
}

// List names what is in a folder of the tree, in the order of the names, and
// refuses a link. A folder that is not there holds nothing.
func (t *Tree) List(name string) ([]runner.Entry, error) {
	if place, err := t.look(name); err != nil {
		return nil, err
	} else if place == cleanup.Linked {
		return nil, fmt.Errorf("%s %w", t.join(name), ErrLink)
	}
	dir, err := t.root.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer dir.Close() //nolint:errcheck // nothing was written through it
	names, err := dir.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	slices.Sort(names)
	var entries []runner.Entry
	for _, each := range names {
		info, err := t.root.Lstat(path.Join(name, each))
		if err != nil {
			continue // it went away since its folder was read
		}
		entries = append(entries, runner.Entry{Name: each, Kind: kindOf(info), Changed: info.ModTime()})
	}
	return entries, nil
}

// Files lists the files below a folder of the tree at any depth, with their
// names from the tree.
func (t *Tree) Files(dir string) ([]runner.Entry, error) {
	entries, err := t.List(dir)
	var files []runner.Entry
	for _, e := range entries {
		e.Name = path.Join(dir, e.Name)
		switch e.Kind {
		case runner.File:
			files = append(files, e)
		case runner.Folder:
			below, inner := t.Files(e.Name)
			files, err = append(files, below...), errors.Join(err, inner)
		}
	}
	return files, err
}

func kindOf(info fs.FileInfo) runner.Kind {
	switch {
	case info.IsDir():
		return runner.Folder
	case isLink(info):
		return runner.Link
	default:
		return runner.File
	}
}

// Changed says when a file was last written: the zero time if it cannot tell.
func (t *Tree) Changed(name string) (time.Time, error) {
	info, err := t.root.Lstat(name)
	if err != nil {
		return time.Time{}, err
	}
	return info.ModTime(), nil
}

// HasFile says whether the name is a file, and no folder.
func (t *Tree) HasFile(name string) bool {
	info, err := t.root.Stat(name)
	return err == nil && info.Mode().IsRegular()
}

// Stamp dates a file in a folder of the tree, and makes it if it is not there.
// It does not touch what a link leads to.
func (t *Tree) Stamp(folder, file string, now time.Time) error {
	name := path.Join(folder, file)
	for _, each := range []string{folder, name} {
		if place, err := t.look(each); err != nil {
			return err
		} else if place == cleanup.Linked {
			return fmt.Errorf("%s %w", t.join(each), ErrLink)
		}
	}
	opened, err := t.root.OpenFile(name, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if err := opened.Close(); err != nil {
		return err
	}
	return t.root.Chtimes(name, now, now)
}

// LinkedTo names the folder of the tree that a link in it leads to, or "".
func (t *Tree) LinkedTo(link string) string {
	if place, err := t.look(link); err != nil || place != cleanup.Linked {
		return ""
	}
	return t.folderAt(t.join(link))
}

// Holding names the folder directly in the tree that a path of the system lies
// in, or "". It compares folders and not names, so links on the way do not
// matter.
func (t *Tree) Holding(path string) string {
	for {
		if name := t.folderAt(path); name != "" {
			return name
		}
		above := filepath.Dir(path)
		if above == path {
			return ""
		}
		path = above
	}
}

// folderAt names the folder directly in the tree that a path leads to, or "".
func (t *Tree) folderAt(path string) string {
	target, err := os.Stat(path)
	if err != nil {
		return ""
	}
	entries, _ := t.List(".")
	for _, e := range entries {
		if e.Kind != runner.Folder {
			continue
		}
		if info, err := t.root.Lstat(e.Name); err == nil && os.SameFile(info, target) {
			return e.Name
		}
	}
	return ""
}

// RemoveFiles deletes files, and names those that are gone now because of it.
func (t *Tree) RemoveFiles(names []string) (removed []string, err error) {
	var kept []error
	for _, name := range names {
		info, err := t.root.Lstat(name)
		if err == nil && info.IsDir() {
			err = fmt.Errorf("%s is a folder", t.join(name))
		}
		if err == nil {
			err = t.root.Remove(name)
		}
		switch {
		case err == nil:
			removed = append(removed, name)
		case !errors.Is(err, fs.ErrNotExist):
			kept = append(kept, err)
		}
	}
	return removed, errors.Join(kept...)
}

// Any says whether one of the names is there, as a folder or as a link.
func (t *Tree) Any(names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		place, err := t.look(name)
		return err != nil || place != cleanup.Missing
	})
}

// Retired is a set of folders that left their place for the trash.
type Retired struct {
	tree  *Tree
	moved []moved
}

// moved is one folder, and the place in the trash that is its own: two folders
// can have the same last name.
type moved struct{ name, place string }

func (m moved) inTrash() string { return path.Join(m.place, path.Base(m.name)) }

// Moved names the folders that are in the trash.
func (r Retired) Moved() []string {
	var names []string
	for _, m := range r.moved {
		names = append(names, m.name)
	}
	return names
}

// Retire moves folders of the tree into its trash. A folder that is not there
// is skipped. One that cannot be moved, such as one that a program of Windows
// has open, stays whole in its place and is named in the error.
func (t *Tree) Retire(names []string) (Retired, error) {
	retired := Retired{tree: t}
	var kept []error
	for _, name := range names {
		place, err := t.look(name)
		switch {
		case err != nil:
			kept = append(kept, err)
		case place == cleanup.Linked:
			kept = append(kept, fmt.Errorf("%s %w", t.join(name), ErrLink))
		case place.MayRetire():
			m := moved{name: name}
			if m.place, err = t.newPlace(); err != nil {
				return retired, errors.Join(append(kept, err)...)
			}
			if err := t.root.Rename(name, m.inTrash()); err != nil {
				kept = append(kept, err)
				_ = t.root.Remove(m.place)
				continue
			}
			retired.moved = append(retired.moved, m)
		}
	}
	t.dropEmptyTrash()
	return retired, errors.Join(kept...)
}

// newPlace makes a folder in the trash. What an interrupted sweep left there
// keeps its own.
func (t *Tree) newPlace() (string, error) {
	if err := t.mkdir(cleanup.Trash); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	if place, err := t.look(cleanup.Trash); err != nil {
		return "", err
	} else if place == cleanup.Linked {
		return "", fmt.Errorf("%s %w", t.join(cleanup.Trash), ErrLink)
	}
	for number := 0; ; number++ {
		place := path.Join(cleanup.Trash, strconv.Itoa(number))
		if err := t.mkdir(place); !errors.Is(err, fs.ErrExist) {
			return place, err
		}
	}
}

// mkdir makes a folder that belongs to the owner of the tree. The next sweep
// may run as that user, and must be able to clear what this one leaves.
func (t *Tree) mkdir(name string) error {
	if err := t.root.Mkdir(name, 0o700); err != nil {
		return err
	}
	return t.handOver(name)
}

// PutBack returns the folders to their place. One that was made again
// meanwhile is not overwritten: the old one stays in the trash and is named.
func (r Retired) PutBack() (left []string) {
	for _, m := range r.moved {
		if _, err := r.tree.root.Lstat(m.name); !errors.Is(err, fs.ErrNotExist) {
			left = append(left, m.name)
			continue
		}
		if err := r.tree.root.Rename(m.inTrash(), m.name); err != nil {
			left = append(left, m.name)
			continue
		}
		_ = r.tree.root.Remove(m.place)
	}
	r.dropEmptyTrash()
	return left
}

// Delete empties the trash of these folders. What it cannot delete stays there
// for the next sweep.
func (r Retired) Delete() error {
	var kept []error
	for _, m := range r.moved {
		kept = append(kept, r.tree.removeAll(m.place))
	}
	r.dropEmptyTrash()
	return errors.Join(kept...)
}

func (r Retired) dropEmptyTrash() {
	if len(r.moved) > 0 {
		r.tree.dropEmptyTrash()
	}
}

// dropEmptyTrash removes the trash if it holds nothing; the system refuses to
// remove it otherwise.
func (t *Tree) dropEmptyTrash() {
	if place, err := t.look(cleanup.Trash); err == nil && place.MayRetire() {
		_ = t.root.Remove(cleanup.Trash)
	}
}

// HasTrash says whether an interrupted sweep left something behind.
func (t *Tree) HasTrash() bool {
	_, err := t.root.Lstat(cleanup.Trash)
	return err == nil
}

// ClearTrash deletes what an interrupted sweep left behind.
func (t *Tree) ClearTrash() error {
	if place, err := t.look(cleanup.Trash); err != nil {
		return err
	} else if place == cleanup.Linked {
		return fmt.Errorf("%s %w", t.join(cleanup.Trash), ErrLink)
	}
	return t.removeAll(cleanup.Trash)
}

// removeAll also deletes folders without the write permission, which is how Go
// keeps its module cache.
func (t *Tree) removeAll(name string) error {
	if err := t.root.RemoveAll(name); err == nil {
		return nil
	}
	_ = t.makeWritable(name) // the second try says what is still in the way
	return t.root.RemoveAll(name)
}

func (t *Tree) makeWritable(name string) error {
	below, err := t.root.OpenRoot(name)
	if err != nil {
		return err
	}
	defer below.Close() //nolint:errcheck // nothing was written through it
	return fs.WalkDir(below.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return err
		}
		return below.Chmod(name, 0o700)
	})
}
