package folders

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrLocked says that another sweep holds the lock.
var ErrLocked = errors.New("another sweep holds the lock")

// Lock lets one sweep at a time use the trash. A second one would take what the
// first has just moved for a leftover. The lock is on the open file, not the
// file itself, which stays: when the process ends in any way, the system lets
// go (glossary/: sweepLock).
func Lock(path string) (release func(), err error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil { //nolint:gosec // G703: a fixed name below the user's home
		return nil, err
	}
	return lockFile(path)
}
