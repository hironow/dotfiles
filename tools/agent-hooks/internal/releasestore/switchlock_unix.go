//go:build unix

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
// system drops it when the process ends, killed or not.
type switchLock struct{ file *os.File }

// takeSwitchLock takes the lock, waiting up to switchLockWait. Past that, it
// names the holder from its line and gives up.
func takeSwitchLock(disk releaseDisk, state string, argv []string) (switchLock, error) {
	if err := makeDirectories(disk, state, 0o700); err != nil {
		return switchLock{}, err
	}
	path := filepath.Join(state, "switch.lock")
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return switchLock{}, err
	}
	deadline := time.Now().Add(switchLockWait)
	for {
		err := flock(file, syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			file.Close()
			return switchLock{}, err
		}
		if !time.Now().Before(deadline) {
			holder, _ := io.ReadAll(io.NewSectionReader(file, 0, 4096))
			file.Close()
			return switchLock{}, fmt.Errorf("another run holds %s, waited %s: %s", path, switchLockWait, strings.TrimSpace(string(holder)))
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err := writeHolder(file, argv); err != nil {
		file.Close()
		return switchLock{}, err
	}
	return switchLock{file}, nil
}

func (l switchLock) release() { l.file.Close() }
