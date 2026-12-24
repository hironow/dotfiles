//go:build !windows

package folders

import (
	"errors"
	"os"
	"syscall"
)

func lockFile(path string) (release func(), err error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // G304: a fixed name below the user's home
	if err != nil {
		return nil, err
	}
	return hold(file)
}

// Lock lets one sweep at a time work in the tree. The lock is on the folder
// itself, so it leaves no file that another user could not open.
func (t *Tree) Lock() (release func(), err error) {
	folder, err := t.root.Open(".")
	if err != nil {
		return nil, err
	}
	return hold(folder)
}

func hold(file *os.File) (release func(), err error) {
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrLocked
		}
		return nil, err
	}
	return func() { _ = file.Close() }, nil
}
