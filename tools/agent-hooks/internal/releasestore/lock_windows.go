//go:build windows

package releasestore

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// lockFileName is the build lock inside a releases directory. POSIX locks
// the directory itself with flock, which Windows cannot do, so the lock is
// a file. gc ignores it: it reads only entries named by 16 hex digits.
//
// No build removes it. While Windows deletes a file, it answers an open of
// the same name with "access denied", so a waiting build would fail.
const lockFileName = ".build.lock"

// errorSharingViolation is ERROR_SHARING_VIOLATION: someone holds the file
// open and does not share the access this open asks for.
const errorSharingViolation = syscall.Errno(32)

// errLocked reports that another build holds the lock right now.
var errLocked = errors.New("another build holds the releases lock")

// releasesLock is a build's exclusive lock on its releases directory. The
// system closes the handle when the process ends, killed or not, so a dead
// build leaves no stale lock.
type releasesLock struct{ file *os.File }

// lockReleases makes the releases directory and its parents if needed and
// locks it, waiting for another build if it has to.
func lockReleases(releases string, stderr io.Writer) (releasesLock, error) {
	said := false
	for {
		lock, err := lockReleasesOnce(releases)
		if !errors.Is(err, errLocked) {
			return lock, err
		}
		if !said {
			fmt.Fprintf(stderr, "hookrelease: waiting for another build in %s\n", releases)
			said = true
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// lockReleasesOnce tries once and reports errLocked when another build has
// it. The caller that waits is lockReleases.
func lockReleasesOnce(releases string) (releasesLock, error) {
	if err := os.MkdirAll(releases, 0o755); err != nil { //nolint:gosec // G703: the user's own releases directory, or the one --into names
		return releasesLock{}, err
	}
	file, err := openExclusive(filepath.Join(releases, lockFileName), 0)
	if err != nil {
		return releasesLock{}, err
	}
	return releasesLock{file}, nil
}

func (l releasesLock) release() { l.file.Close() }

// openExclusive takes a lock file: it asks for write access and shares
// read only, so a second holder is refused while a reporter can still read
// the record. A reporter asks for read access and shares read and write,
// so it never refuses a holder. Both locks on Windows, the releases lock
// and the switch lock, are these two opens.
func openExclusive(path string, flags uint32) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(name,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ,
		nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL|flags, 0)
	if errors.Is(err, errorSharingViolation) {
		return nil, errLocked
	}
	if err != nil {
		return nil, &os.PathError{Op: "createfile", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}

// openSharedForReading is the reporter's open.
func openSharedForReading(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(name,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL|syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, &os.PathError{Op: "createfile", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}
