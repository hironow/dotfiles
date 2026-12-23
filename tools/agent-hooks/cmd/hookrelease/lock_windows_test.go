//go:build windows

package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// holdLockForHelper is the child process of TestAKilledHolderFreesTheLock:
// it takes the lock and then waits to be killed.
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

	var waited strings.Builder
	if _, err := lockReleasesOnce(releases, &waited); err == nil {
		t.Fatal("a second build took the lock while the first held it")
	}

	if err := child.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = child.Wait()

	deadline := time.Now().Add(30 * time.Second)
	for {
		lock, err := lockReleasesOnce(releases, &waited)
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

// A reporter reads the holder's record while the lock is held, and taking
// the lock is never refused because a reporter has the file open.
func TestAReaderNeitherTakesNorBlocksTheLock(t *testing.T) {
	releases := filepath.Join(t.TempDir(), "releases")
	if err := os.MkdirAll(releases, 0o755); err != nil {
		t.Fatal(err)
	}
	lock, err := lockReleases(releases, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.record([]byte("holder\n")); err != nil {
		t.Fatalf("the holder cannot write its record: %v", err)
	}

	record, err := readLockRecord(releases)
	if err != nil {
		t.Fatalf("a reporter cannot read the holder's record: %v", err)
	}
	if string(record) != "holder\n" {
		t.Errorf("record = %q, want %q", record, "holder\n")
	}

	// A reader open at the moment the holder goes away must not make the
	// next build's lock attempt fail.
	reader, err := openLockForReading(releases)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	lock.release()

	again, err := lockReleasesOnce(releases, os.Stderr)
	if err != nil {
		t.Fatalf("a reader made a lock attempt fail: %v", err)
	}
	again.release()
}
