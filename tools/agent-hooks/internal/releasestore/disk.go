package releasestore

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

// Disk is this machine's disk for the files and links of the wiring. Each
// change replaces the old value in one step, and has reached the disk when
// its call returns.
type Disk struct{}

// Entry says what is at path, and where a symlink points as it is written.
func (Disk) Entry(path string) (switchjournal.Entry, string, error) {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return switchjournal.Nothing, "", nil
	case err != nil:
		return switchjournal.Nothing, "", err
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := os.Readlink(path)
		return switchjournal.Symlink, target, err
	case info.Mode().IsRegular():
		return switchjournal.RegularFile, "", nil
	default:
		return switchjournal.Other, "", nil
	}
}

// Read is a whole file, and nil when there is none.
func (Disk) Read(path string) ([]byte, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

// Names are the names in a directory, sorted, and none when it is not there.
func (Disk) Names(directory string) ([]string, error) {
	entries, err := os.ReadDir(directory)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names, err
}

// Replace writes a whole file in place of the old one, with its mode. A new
// file, and each directory it needs, is the user's only.
func (Disk) Replace(path string, data []byte) (err error) {
	directory := filepath.Dir(path)
	if err := makeDirectories(systemDisk{}, directory, 0o700); err != nil {
		return err
	}
	mode := fs.FileMode(0o600)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	file, err := os.CreateTemp(directory, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, err = file.Write(data)
	if err := errors.Join(err, file.Chmod(mode), file.Sync(), file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), path); err != nil {
		return err
	}
	return syncDirectory(directory)
}

// Link points the symlink at path at target, whatever target names.
func (Disk) Link(path, target string) error { return replaceLink(systemDisk{}, path, target) }

// Remove takes a file away.
func (Disk) Remove(path string) error {
	if err := os.Remove(path); err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}
