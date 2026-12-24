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
	logs := []string{"a job ran", "/r/gc.sh is not a valid path to a script", "another job"}
	if got := Refusals(logs, "/r/gc.sh is not a valid path to a script"); got != 1 {
		t.Errorf("%d", got)
	}
	if got := Refusals(logs, "/other/gc.sh is not a valid path to a script"); got != 0 {
		t.Errorf("%d", got)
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
