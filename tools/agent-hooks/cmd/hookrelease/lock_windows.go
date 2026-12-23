//go:build windows

package main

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
const lockFileName = ".build.lock"

// errorSharingViolation is ERROR_SHARING_VIOLATION: someone holds the file
// open and does not share the access this open asks for.
const errorSharingViolation = syscall.Errno(32)

// errLocked reports that another build holds the lock right now.
var errLocked = errors.New("another build holds the releases lock")

// releasesLock is a build's exclusive lock on its releases directory. The
// system closes the handle when the process ends, killed or not, so a dead
// build leaves no stale lock.
type releasesLock struct {
	file    *os.File
	path    string
	created []string
}

// lockReleases makes the releases directory and its parents if needed and
// locks it, waiting for another build if it has to.
func lockReleases(releases string, stderr io.Writer) (releasesLock, error) {
	said := false
	for {
		lock, err := lockReleasesOnce(releases, stderr)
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
func lockReleasesOnce(releases string, _ io.Writer) (releasesLock, error) {
	var created []string
	fail := func(err error) (releasesLock, error) {
		removeEmptyDirectories(created)
		return releasesLock{}, err
	}
	for range 10 {
		made, err := makeReleaseParents(releases)
		created = deepestFirst(append(created, made...))
		if err != nil {
			return fail(err)
		}
		testHookBeforeOpen()
		path := filepath.Join(releases, lockFileName)
		file, err := openExclusive(path)
		if errors.Is(err, os.ErrNotExist) {
			// A failed first build removed the directory between the two
			// steps, as on POSIX.
			continue
		}
		if err != nil {
			if errors.Is(err, errLocked) {
				removeEmptyDirectories(created)
				return releasesLock{}, errLocked
			}
			return fail(err)
		}
		return releasesLock{file: file, path: path, created: created}, nil
	}
	return fail(fmt.Errorf("%s kept changing while this build waited for it", releases))
}

// openExclusive takes a lock file: it asks for write access and shares
// read only, so a second holder is refused while a reporter can still read
// the record. A reporter asks for read access and shares read and write,
// so it never refuses a holder. Both locks on Windows, the releases lock
// and the switch lock, are these two opens.
func openExclusive(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(name,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		syscall.FILE_SHARE_READ,
		nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, errorSharingViolation) {
		return nil, errLocked
	}
	if err != nil {
		return nil, &os.PathError{Op: "createfile", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}

// openLockForReading opens the lock file the way a reporter must: read
// access, sharing read and write, so an open reader never makes a build's
// lock attempt fail.
func openLockForReading(releases string) (*os.File, error) {
	return openSharedForReading(filepath.Join(releases, lockFileName))
}

// openSharedForReading is the reporter's open, for any lock file.
func openSharedForReading(path string) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	handle, err := syscall.CreateFile(name,
		syscall.GENERIC_READ,
		syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return nil, &os.PathError{Op: "createfile", Path: path, Err: err}
	}
	return os.NewFile(uintptr(handle), path), nil
}

// readLockRecord returns what the holder wrote about itself, for a message
// that names who is holding the lock.
func readLockRecord(releases string) ([]byte, error) {
	file, err := openLockForReading(releases)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	return io.ReadAll(file)
}

// record replaces the holder's own description in the lock file.
func (l releasesLock) record(what []byte) error {
	if err := l.file.Truncate(0); err != nil {
		return err
	}
	if _, err := l.file.WriteAt(what, 0); err != nil {
		return err
	}
	return l.file.Sync()
}

// release closes the handle, removes the lock file when nobody else holds
// it, and removes the directories this build made if they are still empty.
func (l releasesLock) release() {
	if l.file != nil {
		l.file.Close()
		// Another holder keeps it open without sharing deletes, so this
		// fails harmlessly while a build is running.
		_ = os.Remove(l.path)
	}
	removeEmptyDirectories(l.created)
}
