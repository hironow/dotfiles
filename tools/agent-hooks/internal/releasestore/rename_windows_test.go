//go:build windows

package releasestore

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// heldDirectory is a directory with one file that another program, such as a
// virus scanner, still has open.
func heldDirectory(t *testing.T) (string, *os.File) {
	t.Helper()
	directory := filepath.Join(t.TempDir(), "build")
	if err := os.Mkdir(directory, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "agent-hook.exe")
	mustWrite(t, path, []byte("release"))
	held, err := openSharedForReading(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { held.Close() })
	return directory, held
}

func TestRenameWaitsForAProgramThatHasAFileOpen(t *testing.T) {
	// given a finished build that another program lets go of a moment later
	directory, held := heldDirectory(t)
	time.AfterFunc(200*time.Millisecond, func() { held.Close() })
	// when it is renamed
	to := filepath.Join(filepath.Dir(directory), "published")
	err := systemDisk{}.Rename(directory, to)
	// then the rename succeeds
	if err != nil {
		t.Fatal(err)
	}
	if got := string(mustRead(t, filepath.Join(to, "agent-hook.exe"))); got != "release" {
		t.Fatalf("renamed %q", got)
	}
}

func TestRenameReportsAProgramThatKeepsAFileOpen(t *testing.T) {
	// given a finished build that another program keeps open
	directory, _ := heldDirectory(t)
	// when it is renamed, with little patience
	err := renameWhenFree(directory, directory+"-published", 100*time.Millisecond)
	// then the refusal is the answer
	if !errors.Is(err, syscall.ERROR_ACCESS_DENIED) {
		t.Fatalf("rename = %v, want access denied", err)
	}
}

func TestRenameDoesNotWaitForAnythingElse(t *testing.T) {
	// given a directory that is not there
	missing := filepath.Join(t.TempDir(), "missing")
	// when it is renamed, with more patience than the test has
	done := make(chan error, 1)
	go func() { done <- renameWhenFree(missing, missing+"-published", time.Hour) }()
	// then the answer comes at once
	select {
	case err := <-done:
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("rename = %v, want not found", err)
		}
	case <-time.After(time.Minute):
		t.Fatal("rename waits for a directory that is not there")
	}
}
