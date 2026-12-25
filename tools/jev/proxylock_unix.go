//go:build !windows

package main

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// Lock takes the launch lock with an exclusive flock on a file that is never
// removed. The kernel drops the lock when this process ends, however it ends,
// so a launch that is killed leaves the next one nothing to clear. The file
// staying behind is what makes that work: it is the thing being locked, not
// the lock itself.
func (proxyHost) Lock(path string) (func(), bool) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G703: the launcher's own state directory under the user's home.
		return func() {}, false
	}
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600) //nolint:gosec // G703: the launcher's own lock file under the user's home.
	if err != nil {
		return func() {}, false
	}
	if err := flockExclusive(file); err != nil {
		file.Close()
		return func() {}, false
	}
	return func() { file.Close() }, true
}

// flockExclusive asks for the lock without waiting, and keeps asking only
// while a signal interrupts the call.
func flockExclusive(file *os.File) error {
	for {
		err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
	}
}
