//go:build windows

package releasestore

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// switchLock is the exclusive lock on <state>/dotfiles/agent-hooks/
// switch.lock that sync, uninstall, install, gc, and switch share. The
// system closes the handle when the process ends, killed or not.
type switchLock struct{ file *os.File }

// takeSwitchLock takes the lock, waiting up to switchLockWait. Past that, it
// names the holder from its line and gives up. The open itself is the lock
// here, so the holder shares read access and the waiting run reads the
// holder's line through a second, read-only open.
func takeSwitchLock(disk releaseDisk, state string, argv []string) (switchLock, error) {
	if err := makeDirectories(disk, state, 0o700); err != nil {
		return switchLock{}, err
	}
	path := filepath.Join(state, "switch.lock")
	deadline := time.Now().Add(switchLockWait)
	for {
		file, err := openExclusive(path, syscall.FILE_FLAG_OPEN_REPARSE_POINT)
		if err == nil {
			if err := plainLock(path, file); err != nil {
				file.Close()
				return switchLock{}, err
			}
			if err := writeHolder(file, argv); err != nil {
				file.Close()
				return switchLock{}, err
			}
			return switchLock{file}, nil
		}
		if !errors.Is(err, errLocked) {
			return switchLock{}, err
		}
		if !time.Now().Before(deadline) {
			return switchLock{}, fmt.Errorf("another run holds %s, waited %s: %s", path, switchLockWait, strings.TrimSpace(string(readHolder(path))))
		}
		time.Sleep(100 * time.Millisecond)
	}
}

// Check the open handle before writing or reporting the holder.
func plainLock(path string, file *os.File) error {
	var found syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &found); err != nil {
		return fmt.Errorf("inspect %s: %w", path, err)
	}
	switch {
	case found.FileAttributes&syscall.FILE_ATTRIBUTE_REPARSE_POINT != 0:
		return notPlainLock(path, "a link")
	case found.FileAttributes&syscall.FILE_ATTRIBUTE_DIRECTORY != 0:
		return notPlainLock(path, "a folder")
	case found.NumberOfLinks != 1:
		return notPlainLock(path, "not a file with a single name")
	}
	return nil
}

// readHolder reports what the holder wrote, or nothing when it cannot be
// read. A reporter never takes the lock and never refuses a holder.
func readHolder(path string) []byte {
	file, err := openSharedForReading(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	if plainLock(path, file) != nil {
		return nil
	}
	line, _ := io.ReadAll(io.LimitReader(file, 4096))
	return line
}

func (l switchLock) release() { l.file.Close() }
