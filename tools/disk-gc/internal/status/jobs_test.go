package status

import (
	"slices"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
)

func TestTheProgramsThatWaitForAJobAreCounted(t *testing.T) {
	if got := Listeners([]string{"Runner.Listener", "Runner.Listener.exe", "runner.listener.EXE", "bash"}); got != 3 {
		t.Errorf("%d", got)
	}
	if got := Listeners(nil); got != 0 {
		t.Errorf("%d", got)
	}
}

// Only a job newer than the hook says anything about it: a job older than the
// repair would keep the report red for ever.
func TestOnlyAJobLogNewerThanTheHookCounts(t *testing.T) {
	set := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)
	entries := []runner.Entry{
		{Name: "Worker_new.log", Kind: runner.File, Changed: set.Add(time.Minute)},
		{Name: "Worker_old.log", Kind: runner.File, Changed: set.Add(-time.Minute)},
		{Name: "Runner_new.log", Kind: runner.File, Changed: set.Add(time.Minute)},
		{Name: "Worker_new.txt", Kind: runner.File, Changed: set.Add(time.Minute)},
		{Name: "Worker_dir.log", Kind: runner.Folder, Changed: set.Add(time.Minute)},
	}
	if got := JobLogs(entries, set); !slices.Equal(got, []string{"Worker_new.log"}) {
		t.Errorf("%q", got)
	}
}

func TestAProgramThatIsNotTheListenerIsNotCounted(t *testing.T) {
	if got := Listeners([]string{"bash", "Runner.Worker", "disk-gc"}); got != 0 {
		t.Errorf("%d", got)
	}
}

func TestOnlyALogThatCarriesTheRefusalCounts(t *testing.T) {
	const refusal = "/r/gc.sh is not a valid path to a script"
	if Refused("a job ran", refusal) || Refused(refusal, "/other/gc.sh is not a valid path to a script") {
		t.Error("a log that says nothing about this hook counted")
	}
	if !Refused("a job ran\n"+refusal+"\nand stopped", refusal) {
		t.Error("the refusal of this hook did not count")
	}
}

// A log written at the very moment the hook was set is older evidence: the
// job was already running when the repair landed.
func TestALogOfTheMomentTheHookWasSetProvesNothing(t *testing.T) {
	set := time.Date(2026, 12, 24, 3, 0, 0, 0, time.UTC)
	entries := []runner.Entry{{Name: "Worker_1.log", Kind: runner.File, Changed: set}}
	if got := JobLogs(entries, set); got != nil {
		t.Errorf("%q", got)
	}
}
