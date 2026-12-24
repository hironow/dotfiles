package runner

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
)

func TestTheJobCheckKnowsItsOwnJobFromAnotherOne(t *testing.T) {
	const (
		quiet  = "    1     0 systemd\n   40     1 bash\n   50    40 disk-gc\n   51    50 ps\n"
		inJob  = "    1     0 systemd\n   20     1 Runner.Listener\n   30    20 Runner.Worker\n   40    30 bash\n   50    40 disk-gc\n"
		other  = "   90     1 Runner.Worker\n"
		zombie = "   91     1 Runner.Worker <defunct>\n"
	)
	for name, c := range map[string]struct {
		list          string
		always, atEnd cleanup.JobCheck
	}{
		"no job":                     {quiet, cleanup.Idle, cleanup.Idle},
		"started by the job":         {inJob, cleanup.Busy, cleanup.Idle},
		"another job":                {quiet + other, cleanup.Busy, cleanup.Busy},
		"the job and another one":    {inJob + other, cleanup.Busy, cleanup.Busy},
		"a job that is just ending":  {quiet + zombie, cleanup.Busy, cleanup.Busy},
		"a name that only starts so": {quiet + "   90     1 Runner.Workers\n", cleanup.Idle, cleanup.Idle},
		"a name with spaces":         {quiet + "   90     1 my Runner.Worker\n", cleanup.Idle, cleanup.Idle},
		"a process without a name":   {quiet + "   90     1 \n", cleanup.Idle, cleanup.Idle},
		"windows line ends":          {strings.ReplaceAll(inJob, "\n", "\r\n"), cleanup.Busy, cleanup.Idle},
		// Windows names the file of the program, whatever its letters.
		"the program of windows": {quiet + "   90     1 Runner.Worker.exe\n", cleanup.Busy, cleanup.Busy},
		"another spelling":       {quiet + "   90     1 RUNNER.WORKER.EXE\n", cleanup.Busy, cleanup.Busy},
	} {
		if got := Check(ReadProcesses(c.list, 0), 50, false); got != c.always {
			t.Errorf("%s: %v, want %v", name, got, c.always)
		}
		if got := Check(ReadProcesses(c.list, 0), 50, true); got != c.atEnd {
			t.Errorf("%s, at the end of a job: %v, want %v", name, got, c.atEnd)
		}
	}
}

// A list that does not show this process, or the first one, hides processes:
// it cannot say that no job is running.
func TestAnIncompleteProcessListIsNoAnswer(t *testing.T) {
	for name, c := range map[string]struct {
		list string
		code int
	}{
		"ps failed":             {"    1     0 systemd\n   50     1 disk-gc\n", 1},
		"ps did not run":        {"", -1},
		"nothing":               {"", 0},
		"without this process":  {"    1     0 systemd\n", 0},
		"without the first one": {"   50     1 disk-gc\n", 0},
		"not a number":          {"    1     0 systemd\n   50     1 disk-gc\n    x     1 a\n", 0},
		"no parent":             {"    1     0 systemd\n   50     1 disk-gc\n   60\n", 0},
	} {
		if got := Check(ReadProcesses(c.list, c.code), 50, false); got != cleanup.Unknown {
			t.Errorf("%s: %v", name, got)
		}
	}
	if got := Check(ReadProcesses("    1     0 init\n   50    60 a\n   60    50 b\n", 0), 50, true); got != cleanup.Idle {
		t.Errorf("a loop of parents: %v", got)
	}
}

// The machine of Windows answers without a program, and has no first process
// with the number 1.
func TestASnapshotOfWindowsNeedsNoFirstProcess(t *testing.T) {
	sweep := Process{ID: 7000, Parent: 6000, Name: "disk-gc.exe"}
	shell := Process{ID: 6000, Parent: 5000, Name: "powershell.exe"}
	job := Process{ID: 5000, Parent: 400, Name: "Runner.Worker.exe"}
	other := Process{ID: 5500, Parent: 400, Name: "Runner.Worker.exe"}
	for name, c := range map[string]struct {
		snapshot      Snapshot
		always, atEnd cleanup.JobCheck
	}{
		"no job": {
			Snapshot{Processes: []Process{sweep, shell}, Whole: true}, cleanup.Idle, cleanup.Idle,
		},
		"the job that ends": {
			Snapshot{Processes: []Process{sweep, shell, job}, Whole: true}, cleanup.Busy, cleanup.Idle,
		},
		"another job too": {
			Snapshot{Processes: []Process{sweep, shell, job, other}, Whole: true}, cleanup.Busy, cleanup.Busy,
		},
		"the list could not be read": {
			Snapshot{Processes: []Process{sweep, shell}}, cleanup.Unknown, cleanup.Unknown,
		},
		"a list without the sweep": {
			Snapshot{Processes: []Process{shell, job}, Whole: true}, cleanup.Unknown, cleanup.Unknown,
		},
	} {
		if got := Check(c.snapshot, sweep.ID, false); got != c.always {
			t.Errorf("%s: %v, want %v", name, got, c.always)
		}
		if got := Check(c.snapshot, sweep.ID, true); got != c.atEnd {
			t.Errorf("%s, at the end of a job: %v, want %v", name, got, c.atEnd)
		}
	}
}
