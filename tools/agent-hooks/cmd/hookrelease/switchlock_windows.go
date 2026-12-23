//go:build windows

package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	json "github.com/goccy/go-json/v2"
)

// switchLockWait is how long a switch waits for another run's lock.
var switchLockWait = 30 * time.Second

// switchLock is the exclusive lock on <state>/dotfiles/agent-hooks/
// switch.lock that sync, uninstall, install, gc, and switch share. The
// system closes the handle when the process ends, killed or not.
type switchLock struct{ file *os.File }

// lockHolder is the one JSON line a holder writes into the lock file, so a
// run that waits can name it. Sync (scripts/agent_hook_wiring.py) writes the
// same line.
type lockHolder struct {
	PID     int      `json:"pid"`
	Argv    []string `json:"argv"`
	Started string   `json:"started"`
}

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
		file, err := openExclusive(path)
		if err == nil {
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

func writeHolder(file *os.File, argv []string) error {
	line, err := json.Marshal(lockHolder{PID: os.Getpid(), Argv: argv, Started: time.Now().UTC().Format(time.RFC3339)})
	if err != nil {
		return err
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	_, err = file.WriteAt(append(line, '\n'), 0)
	return err
}

// readHolder reports what the holder wrote, or nothing when it cannot be
// read. A reporter never takes the lock and never refuses a holder.
func readHolder(path string) []byte {
	file, err := openSharedForReading(path)
	if err != nil {
		return nil
	}
	defer file.Close()
	line, _ := io.ReadAll(io.LimitReader(file, 4096))
	return line
}

func (l switchLock) release() { l.file.Close() }
