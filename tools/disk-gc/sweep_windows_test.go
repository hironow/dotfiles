package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
)

// Windows answers without a program, so the sweep takes the snapshot itself.
// It has to hold the process that asks for it, or no stage may delete.
func TestTheSnapshotOfWindowsHoldsTheSweepItself(t *testing.T) {
	snapshot := systemProcesses(nil)
	if !snapshot.Whole {
		t.Fatal("the processes of this machine could not be read")
	}
	if got := runner.Check(snapshot, os.Getpid(), false); got == cleanup.Unknown {
		t.Errorf("the snapshot does not hold this process: %v", got)
	}
}

// Three things defeat a plain delete on Windows: a junction, whose target
// belongs to somebody else; a file that is marked read-only, as git marks the
// files of its object store; and a path longer than 260 characters, which
// node_modules reaches on its own.
func TestAWorkspaceOfWindowsGoesWholeAndTakesNothingElse(t *testing.T) {
	h := newHost(t)
	h.windows(t)
	cold := h.at("_work/cold")

	// A junction out of the workspace, to a folder that nobody may touch.
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	put(t, filepath.Join(elsewhere, "keep.txt"))
	link(t, elsewhere, filepath.Join(cold, "linked"))

	readOnly := filepath.Join(cold, ".git", "objects", "ab", "object")
	put(t, readOnly)
	if err := os.Chmod(readOnly, 0o444); err != nil {
		t.Fatal(err)
	}

	deep := cold
	for range 12 {
		deep = filepath.Join(deep, strings.Repeat("n", 24))
	}
	put(t, filepath.Join(deep, "index.js"))
	if len(filepath.Join(deep, "index.js")) <= 260 {
		t.Fatalf("the path is only %d characters long", len(deep))
	}

	// The whole workspace is older than the retention; the stamp decides.
	stale := time.Now().Add(-8 * 24 * time.Hour)
	if err := os.Chtimes(cold, stale, stale); err != nil {
		t.Fatal(err)
	}

	out, code := h.run(t)
	if code != 0 || exists(cold) {
		t.Errorf("exit %d, the workspace is still there: %v\n%s", code, exists(cold), out)
	}
	if !exists(filepath.Join(elsewhere, "keep.txt")) {
		t.Errorf("the sweep went through the junction and deleted what it leads to\n%s", out)
	}
	h.wantNoTrash(t)
}
