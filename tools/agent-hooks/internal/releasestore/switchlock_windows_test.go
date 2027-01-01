//go:build windows

package releasestore

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// A second run is refused while the first holds the switch lock, and the
// message names the holder, which it can only do because the holder shares
// read access.
func TestSwitchLockNamesTheHolderItWaitedFor(t *testing.T) {
	state := filepath.Join(t.TempDir(), "agent-hooks")
	previous := switchLockWait
	switchLockWait = 200 * time.Millisecond
	t.Cleanup(func() { switchLockWait = previous })

	held, err := takeSwitchLock(systemDisk{}, state, []string{"hookrelease", "switch"})
	if err != nil {
		t.Fatal(err)
	}
	defer held.release()

	_, err = takeSwitchLock(systemDisk{}, state, []string{"hookrelease", "gc"})
	if err == nil {
		t.Fatal("a second run took the switch lock while the first held it")
	}
	for _, want := range []string{strconv.Itoa(os.Getpid()), "switch", "another run holds"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %q: %v", want, err)
		}
	}
}

// Releasing frees it at once, for the next run.
func TestSwitchLockIsFreeAfterRelease(t *testing.T) {
	state := filepath.Join(t.TempDir(), "agent-hooks")
	first, err := takeSwitchLock(systemDisk{}, state, []string{"hookrelease", "switch"})
	if err != nil {
		t.Fatal(err)
	}
	first.release()
	second, err := takeSwitchLock(systemDisk{}, state, []string{"hookrelease", "switch"})
	if err != nil {
		t.Fatalf("the lock stayed held after release: %v", err)
	}
	second.release()
}

// A folder of that name is refused as well, rather than opened.
func TestSwitchLockRefusesAFolder(t *testing.T) {
	state := filepath.Join(t.TempDir(), "agent-hooks")
	if err := os.MkdirAll(filepath.Join(state, "switch.lock"), 0o700); err != nil {
		t.Fatal(err)
	}

	lock, err := takeSwitchLock(systemDisk{}, state, []string{"hookrelease", "switch"})
	if err == nil {
		lock.release()
		t.Fatal("the lock was taken on a folder")
	}
	if !strings.Contains(err.Error(), "switch.lock") {
		t.Errorf("the refusal does not name the place: %v", err)
	}
}

// The state directory belongs to this user alone, as on POSIX.
func TestSwitchLockMakesTheStateDirectory(t *testing.T) {
	state := filepath.Join(t.TempDir(), "deeper", "agent-hooks")
	lock, err := takeSwitchLock(systemDisk{}, state, []string{"hookrelease", "switch"})
	if err != nil {
		t.Fatal(err)
	}
	defer lock.release()
	if info, err := os.Stat(filepath.Join(state, "switch.lock")); err != nil || info.IsDir() {
		t.Fatalf("no lock file in %s: %v", state, err)
	}
}
