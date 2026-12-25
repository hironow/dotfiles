//go:build windows

package releasestore

import (
	"errors"
	"os"
	"syscall"
	"time"
)

// renameWhenFree renames a file or a directory. Windows refuses to rename a
// directory while any program has a file in it open, and a virus scanner
// opens each program that was just written. So it waits up to patience for
// the other program to finish, and then returns the refusal.
func renameWhenFree(oldpath, newpath string, patience time.Duration) error {
	deadline := time.Now().Add(patience)
	for {
		err := os.Rename(oldpath, newpath)
		if !refusedAsOpen(err) || !time.Now().Before(deadline) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// refusedAsOpen reports the two answers Windows gives for a name in use.
func refusedAsOpen(err error) bool {
	return errors.Is(err, syscall.ERROR_ACCESS_DENIED) || errors.Is(err, errorSharingViolation)
}
