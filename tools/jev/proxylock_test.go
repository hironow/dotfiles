package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

// helperEnv names the lock file for the child process below. A test binary
// started with it set takes the launch lock and holds it until it is killed.
const helperEnv = "JEV_TEST_LAUNCH_LOCK"

// TestLaunchLockHelper is the child process of TestAKilledLaunchLeavesNoLock.
// Without the environment variable it is an ordinary, skipped test.
func TestLaunchLockHelper(t *testing.T) {
	path := os.Getenv(helperEnv)
	if path == "" {
		t.Skip("this test is the child process of TestAKilledLaunchLeavesNoLock")
	}
	if _, taken := (proxyHost{}).Lock(path); !taken {
		os.Exit(3)
	}
	time.Sleep(2 * time.Minute)
	os.Exit(4)
}

func TestAKilledLaunchLeavesNoLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "headroom.lock")
	child := exec.Command(os.Args[0], "-test.run=TestLaunchLockHelper", "-test.v")
	child.Env = append(os.Environ(), helperEnv+"="+path)
	if err := child.Start(); err != nil {
		t.Fatalf("starting the holder: %v", err)
	}
	t.Cleanup(func() {
		_ = child.Process.Kill()
		_, _ = child.Process.Wait()
	})

	waitFor(t, "the child to hold the lock", func() bool {
		release, taken := (proxyHost{}).Lock(path)
		if taken {
			release()
		}
		return !taken
	})

	if err := child.Process.Kill(); err != nil {
		t.Fatalf("killing the holder: %v", err)
	}
	if _, err := child.Process.Wait(); err != nil {
		t.Fatalf("reaping the holder: %v", err)
	}

	waitFor(t, "the lock to be free again", func() bool {
		release, taken := (proxyHost{}).Lock(path)
		if taken {
			release()
		}
		return taken
	})
}

// TestTheLockFileOutlivesTheLock pins the difference from the file the launch
// used to create and remove: the file stays, the lock does not.
func TestTheLockFileOutlivesTheLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "headroom.lock")
	release, taken := (proxyHost{}).Lock(path)
	if !taken {
		t.Fatal("the first launch did not get the lock")
	}
	if _, second := (proxyHost{}).Lock(path); second {
		t.Fatal("a second launch got the lock while the first held it")
	}
	release()
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("the lock file is gone: %v", err)
	}
	third, taken := (proxyHost{}).Lock(path)
	if !taken {
		t.Fatal("the lock was not free after the first launch released it")
	}
	third()
}

func waitFor(t *testing.T, what string, done func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		if done() {
			return
		}
		if !time.Now().Before(deadline) {
			t.Fatalf("waited 20s for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}
