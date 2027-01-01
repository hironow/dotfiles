package releasestore

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func refuseSwitchLock(t *testing.T, state, what string) {
	t.Helper()
	lock, err := takeSwitchLock(systemDisk{}, state, []string{"hookrelease", "switch"})
	switch {
	case err == nil:
		lock.release()
		t.Errorf("the lock was taken on %s", what)
	case !strings.Contains(err.Error(), filepath.Join(state, "switch.lock")),
		!strings.Contains(err.Error(), "nothing was changed"):
		t.Errorf("the refusal does not name the place: %v", err)
	}
}

func TestSwitchLockLeavesWhatAnotherNameHolds(t *testing.T) {
	for _, one := range []struct {
		name string
		put  func(memo, lock string) error
	}{
		{"a symlink", os.Symlink},
		{"a hard link", os.Link},
	} {
		t.Run(one.name, func(t *testing.T) {
			state := isolatedSwitchState(t)
			memo := filepath.Join(t.TempDir(), "memo.txt")
			if err := os.WriteFile(memo, []byte("keep me\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := one.put(memo, filepath.Join(state, "switch.lock")); err != nil {
				t.Fatal(err)
			}

			refuseSwitchLock(t, state, one.name)

			held, err := os.ReadFile(memo)
			if err != nil || string(held) != "keep me\n" {
				t.Fatalf("memo.txt holds %q (%v); want it as it was", held, err)
			}
		})
	}
}

func TestSwitchLockMakesNoFileALinkNames(t *testing.T) {
	state := isolatedSwitchState(t)
	gone := filepath.Join(t.TempDir(), "gone.txt")
	if err := os.Symlink(gone, filepath.Join(state, "switch.lock")); err != nil {
		t.Fatal(err)
	}

	refuseSwitchLock(t, state, "a link to nothing")

	if _, err := os.Lstat(gone); !os.IsNotExist(err) {
		t.Fatalf("the link's target was made: %v", err)
	}
}
