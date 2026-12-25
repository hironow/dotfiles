//go:build windows

package releasestore

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A machine that cannot make a symlink is not wired, and says so in one
// line the owner can act on.
func TestSymlinkRefusalNamesDeveloperMode(t *testing.T) {
	err := symlinkRefusal(&os.LinkError{Op: "symlink", Err: errorPrivilegeNotHeld})
	if !strings.Contains(err.Error(), "Developer Mode") || !strings.Contains(err.Error(), "not wired") {
		t.Errorf("the refusal does not name the fix: %v", err)
	}
	if !errors.Is(err, errorPrivilegeNotHeld) {
		t.Error("the refusal hides the system error")
	}
	other := errors.New("some other failure")
	if got := symlinkRefusal(other); !errors.Is(got, other) || got.Error() != other.Error() {
		t.Error("symlinkRefusal rewrites a failure that is not about privilege")
	}
}

// The switch replaces the link in one step while the binary it names is
// running, which is the whole reason the stable path is a symlink.
func TestSwitchReplacesTheLinkWhileTheBinaryRuns(t *testing.T) {
	root := t.TempDir()
	first := fakeRelease(t, root, "0123456789abcdef")
	second := fakeRelease(t, root, "fedcba9876543210")

	home := filepath.Join(root, "current", "claude")
	if _, err := switchLink(systemDisk{}, root, "claude", first); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(home, linkName())

	running := exec.Command(link, "-test.run=TestHelperSleeps")
	running.Env = append(os.Environ(), "HOOKRELEASE_FAKE_SLEEP=1")
	if err := running.Start(); err != nil {
		t.Fatalf("the release does not run through its link: %v", err)
	}
	t.Cleanup(func() {
		_ = running.Process.Kill()
		_ = running.Wait()
	})
	time.Sleep(100 * time.Millisecond)

	previous, err := switchLink(systemDisk{}, root, "claude", second)
	if err != nil {
		t.Fatalf("switching while the binary runs: %v", err)
	}
	if previous != first {
		t.Errorf("previous = %q, want %q", previous, first)
	}
	target, err := os.Readlink(link)
	if err != nil {
		t.Fatal(err)
	}
	if target != second {
		t.Errorf("the link names %q, want %q", target, second)
	}
}

// fakeRelease copies this test binary into root/releases/<id>/<name>, so a
// release that really runs is there without building one.
func fakeRelease(t *testing.T, root, id string) string {
	t.Helper()
	dir := filepath.Join(root, "releases", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, binaryName(hostTarget()))
	if err := os.WriteFile(path, source, 0o755); err != nil {
		t.Fatal(err)
	}
	// The temporary directory can come under its short name (RUNNER~1).
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

// TestHelperSleeps is what the copied test binary runs when the switch test
// starts it: it waits until it is killed.
func TestHelperSleeps(t *testing.T) {
	if os.Getenv("HOOKRELEASE_FAKE_SLEEP") == "" {
		t.Skip("helper process only")
	}
	time.Sleep(time.Minute)
}

// Windows does not delete a program that runs. gc keeps that release whole.
func TestAReleaseThatRunsIsKept(t *testing.T) {
	store := testStore(t)
	path := fakeRelease(t, store.root, "0123456789abcdef")
	running := exec.Command(path, "-test.run=TestHelperSleeps")
	running.Env = append(os.Environ(), "HOOKRELEASE_FAKE_SLEEP=1")
	if err := running.Start(); err != nil {
		t.Fatal(err)
	}
	stop := func() {
		_ = running.Process.Kill()
		_ = running.Wait()
	}
	t.Cleanup(stop)
	time.Sleep(100 * time.Millisecond)

	if err := store.Delete("0123456789abcdef"); !errors.Is(err, ErrRunning) {
		t.Fatalf("deleting a release that runs: %v", err)
	}
	if _, err := os.Stat(path); err != nil {
		t.Errorf("the release is not whole any more: %v", err)
	}
	stop()
	if err := store.Delete("0123456789abcdef"); err != nil {
		t.Errorf("deleting it afterwards: %v", err)
	}
}
