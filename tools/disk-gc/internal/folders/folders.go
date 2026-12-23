// Package folders deletes folders that a job may open at any moment. A folder
// first leaves its place in one step, whole, for a trash next to it. What is
// deleted there has no path that a job knows (glossary/: retirement).
package folders

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
)

// Trash is the folder, inside the parent of what is deleted and so on the same
// disk, that holds retired folders until they are gone.
const Trash = "_disk_gc_trash"

// ErrLink says that a path leads somewhere else. Neither the link nor its
// target is the sweep's to delete.
var ErrLink = errors.New("is a link")

func look(path string) (cleanup.Place, error) {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return cleanup.Missing, nil
	case err != nil:
		return cleanup.Missing, err
	case info.IsDir():
		return cleanup.Present, nil
	case info.Mode()&(fs.ModeSymlink|fs.ModeIrregular) != 0:
		return cleanup.Linked, nil
	default:
		return cleanup.Missing, nil
	}
}

// Measure adds up what a folder holds. The target of a link inside does not
// count, and what cannot be read is left out.
func Measure(path string) cleanup.Folder {
	place, _ := look(path)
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

// Any says whether one of the names is there, as a folder or as a link.
func Any(parent string, names []string) bool {
	return slices.ContainsFunc(names, func(name string) bool {
		place, err := look(filepath.Join(parent, name))
		return err != nil || place != cleanup.Missing
	})
}

// Retired is a set of folders that left their place for the trash.
type Retired struct {
	parent, place string
	moved         []string
}

// Moved names the folders that are in the trash.
func (r Retired) Moved() []string { return r.moved }

// Retire moves folders of one parent into its trash. A folder that is not
// there is skipped. One that cannot be moved, such as one that a program of
// Windows has open, stays whole in its place and is named in the error.
func Retire(parent string, names []string) (Retired, error) {
	var present []string
	var kept []error
	for _, name := range names {
		path := filepath.Join(parent, name)
		place, err := look(path)
		if err != nil {
			kept = append(kept, err)
		} else if place.MayRetire() {
			present = append(present, name)
		} else if place == cleanup.Linked {
			kept = append(kept, fmt.Errorf("%s %w", path, ErrLink))
		}
	}
	if len(present) == 0 {
		return Retired{}, errors.Join(kept...)
	}
	place, err := newPlace(filepath.Join(parent, Trash))
	if err != nil {
		return Retired{}, errors.Join(append(kept, err)...)
	}
	retired := Retired{parent: parent, place: place}
	for _, name := range present {
		if err := os.Rename(filepath.Join(parent, name), filepath.Join(place, name)); err != nil {
			kept = append(kept, err)
			continue
		}
		retired.moved = append(retired.moved, name)
	}
	if len(retired.moved) == 0 {
		retired.dropEmptyTrash()
	}
	return retired, errors.Join(kept...)
}

// newPlace makes a folder of its own for one retirement, so that what an
// interrupted sweep left there is not in the way.
func newPlace(trash string) (string, error) {
	if err := os.Mkdir(trash, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", err
	}
	if place, err := look(trash); err != nil {
		return "", err
	} else if place == cleanup.Linked {
		return "", fmt.Errorf("%s %w", trash, ErrLink)
	}
	return os.MkdirTemp(trash, "")
}

// PutBack returns the folders to their place. One that was made again
// meanwhile is not overwritten: the old one stays in the trash and is named.
func (r Retired) PutBack() (left []string) {
	for _, name := range r.moved {
		path := filepath.Join(r.parent, name)
		if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
			left = append(left, name)
			continue
		}
		if err := os.Rename(filepath.Join(r.place, name), path); err != nil {
			left = append(left, name)
		}
	}
	r.dropEmptyTrash()
	return left
}

// Delete empties the trash of these folders. What it cannot delete stays there
// for the next sweep.
func (r Retired) Delete() error {
	if r.place == "" {
		return nil
	}
	err := removeAll(r.place)
	r.dropEmptyTrash()
	return err
}

// dropEmptyTrash removes the folders of the trash that hold nothing; the
// system refuses to remove the others.
func (r Retired) dropEmptyTrash() {
	if r.place == "" {
		return
	}
	_ = os.Remove(r.place)
	_ = os.Remove(filepath.Join(r.parent, Trash))
}

// HasTrash says whether an interrupted sweep left something behind.
func HasTrash(parent string) bool {
	_, err := os.Lstat(filepath.Join(parent, Trash))
	return err == nil
}

// ClearTrash deletes what an interrupted sweep left behind.
func ClearTrash(parent string) error {
	trash := filepath.Join(parent, Trash)
	if place, err := look(trash); err != nil {
		return err
	} else if place == cleanup.Linked {
		return fmt.Errorf("%s %w", trash, ErrLink)
	}
	return removeAll(trash)
}

// removeAll also deletes folders without the write permission, which is how Go
// keeps its module cache.
func removeAll(path string) error {
	if err := os.RemoveAll(path); err == nil {
		return nil
	}
	_ = makeWritable(path) // the second try says what is still in the way
	return os.RemoveAll(path)
}

func makeWritable(path string) error {
	root, err := os.OpenRoot(path)
	if err != nil {
		return err
	}
	defer root.Close() //nolint:errcheck // nothing was written through it
	return fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.IsDir() {
			return err
		}
		return root.Chmod(name, 0o700)
	})
}
