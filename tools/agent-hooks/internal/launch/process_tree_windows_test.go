//go:build windows

package launch_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/launch"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/process"
)

// The helper reads its part from the environment, because Run passes this
// process's environment on to the child, and the child on to its own.
const (
	treeModeVar = "AGENT_HOOK_TEST_TREE_MODE"
	treeDirVar  = "AGENT_HOOK_TEST_TREE_DIR"
)

// TestWindowsProcessTreeHelper is the fixture, not a test: with the mode
// variable unset it does nothing. "parent" starts a descendant and then
// waits past the deadline; "heartbeat" keeps touching a file forever, so a
// descendant that outlives the deadline leaves a trace without anyone
// listing this machine's processes.
func TestWindowsProcessTreeHelper(t *testing.T) {
	dir := os.Getenv(treeDirVar)
	switch os.Getenv(treeModeVar) {
	case "parent":
		descendant := exec.Command(os.Args[0], "-test.run=TestWindowsProcessTreeHelper") //nolint:gosec // the test binary itself
		descendant.Env = append(os.Environ(), treeModeVar+"=heartbeat")
		if err := descendant.Start(); err != nil {
			t.Fatal(err)
		}
		heartbeat := filepath.Join(dir, "heartbeat")
		for range 500 {
			if info, err := os.Stat(heartbeat); err == nil && info.Size() > 0 {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(time.Minute)
	case "heartbeat":
		// The stop file and the limit are the fixture's own brakes: a
		// descendant that escapes the job must not outlive the test run.
		until := time.Now().Add(time.Minute)
		for time.Now().Before(until) {
			if _, err := os.Stat(filepath.Join(dir, "stop")); err == nil {
				return
			}
			file, err := os.OpenFile(filepath.Join(dir, "heartbeat"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
			if err == nil {
				_, _ = file.WriteString("x")
				_ = file.Close()
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}

// TestExecMachineKillsTheWholeTreeOnWindows is the Windows half of
// TestExecMachineLeavesNoDescendant: the deadline must end the descendant
// too, which the job object gives.
func TestExecMachineKillsTheWholeTreeOnWindows(t *testing.T) {
	dir := t.TempDir()
	t.Cleanup(func() {
		// Whatever the assertions say, the fixture stops with the test.
		if err := os.WriteFile(filepath.Join(dir, "stop"), nil, 0o600); err != nil {
			t.Error(err)
		}
		time.Sleep(100 * time.Millisecond)
	})
	t.Setenv(treeModeVar, "parent")
	t.Setenv(treeDirVar, dir)
	exe := os.Args[0]
	start := time.Now()
	_, err := (launch.ExecMachine{}).Run(process.Command{
		Path:     exe,
		Args:     []string{exe, "-test.run=TestWindowsProcessTreeHelper"},
		Deadline: start.Add(3 * time.Second),
	})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Run = %v, want the deadline", err)
	}
	heartbeat := filepath.Join(dir, "heartbeat")
	before, err := os.Stat(heartbeat)
	if err != nil {
		t.Fatalf("the descendant never started: %v", err)
	}
	time.Sleep(time.Second)
	after, err := os.Stat(heartbeat)
	if err != nil || before.Size() != after.Size() {
		t.Errorf("the descendant outlived the deadline: %d then %d bytes, %v", before.Size(), after.Size(), err)
	}
}

// A deadline that passes while the child is still being started is the
// deadline too, not a failure to put the child into its job.
func TestADeadlineDuringTheStartIsTheDeadline(t *testing.T) {
	exe := os.Args[0]
	for range 20 {
		_, err := (launch.ExecMachine{}).Run(process.Command{
			Path:     exe,
			Args:     []string{exe, "-test.run=TestWindowsProcessTreeHelper"},
			Deadline: time.Now().Add(time.Millisecond),
		})
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Run = %v, want the deadline", err)
		}
	}
}
