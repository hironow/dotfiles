//go:build windows

package releasestore

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// Builds that take and drop the lock at the same moment only ever wait for
// each other. None of them fails.
func TestBuildsThatCrossOnlyWait(t *testing.T) {
	releases := filepath.Join(t.TempDir(), "releases")
	if err := os.MkdirAll(releases, 0o755); err != nil {
		t.Fatal(err)
	}
	end := time.Now().Add(300 * time.Millisecond)
	var builds sync.WaitGroup
	for range 4 {
		builds.Go(func() {
			for time.Now().Before(end) {
				lock, err := lockReleasesOnce(releases)
				if errors.Is(err, errLocked) {
					continue
				}
				if err != nil {
					t.Errorf("a build failed while another one ended: %v", err)
					return
				}
				lock.release()
			}
		})
	}
	builds.Wait()
}

// TestHelperHoldsTheLock is the child process of
// TestAKilledHolderFreesTheLock: it takes the lock and then waits to be
// killed.
func TestHelperHoldsTheLock(t *testing.T) {
	releases := os.Getenv("HOOKRELEASE_TEST_HOLD")
	if releases == "" {
		t.Skip("helper process only")
	}
	if _, err := lockReleases(releases, os.Stderr); err != nil {
		t.Fatalf("helper could not take the lock: %v", err)
	}
	os.Stdout.WriteString("held\n")
	time.Sleep(time.Minute)
}

func helperHoldingTheLock(t *testing.T, releases string) *exec.Cmd {
	t.Helper()
	child := exec.Command(os.Args[0], "-test.run=TestHelperHoldsTheLock", "-test.v")
	child.Env = append(os.Environ(), "HOOKRELEASE_TEST_HOLD="+releases)
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = child.Process.Kill()
		_ = child.Wait()
	})
	buffer := make([]byte, 4096)
	deadline := time.Now().Add(30 * time.Second)
	var seen bytes.Buffer
	for time.Now().Before(deadline) {
		n, err := stdout.Read(buffer)
		seen.Write(buffer[:n])
		if strings.Contains(seen.String(), "held") {
			return child
		}
		if err != nil {
			break
		}
	}
	t.Fatalf("helper never took the lock: %s", seen.String())
	return nil
}

// A second build is refused while the first holds the lock, and gets it
// once the holder's process is gone, killed and without a release call.
func TestAKilledHolderFreesTheLock(t *testing.T) {
	releases := filepath.Join(t.TempDir(), "releases")
	child := helperHoldingTheLock(t, releases)

	if _, err := lockReleasesOnce(releases); !errors.Is(err, errLocked) {
		t.Fatalf("a second build, while the first holds the lock: %v, want errLocked", err)
	}

	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()

	deadline := time.Now().Add(30 * time.Second)
	for {
		lock, err := lockReleasesOnce(releases)
		if err == nil {
			lock.release()
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the lock stayed held after the holder died: %v", err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// A reader that has the lock file open does not refuse the next build.
func TestAReaderDoesNotBlockTheLock(t *testing.T) {
	releases := filepath.Join(t.TempDir(), "releases")
	lock, err := lockReleases(releases, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	reader, err := openSharedForReading(filepath.Join(releases, lockFileName))
	if err != nil {
		t.Fatalf("a reader cannot open the lock file of a running build: %v", err)
	}
	defer reader.Close()
	lock.release()

	again, err := lockReleasesOnce(releases)
	if err != nil {
		t.Fatalf("a reader made a lock attempt fail: %v", err)
	}
	again.release()
}
