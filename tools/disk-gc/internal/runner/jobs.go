package runner

import (
	"strconv"
	"strings"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
)

// worker is the process that a runner starts for each job. Unix names the
// command, Windows the file of the program.
const worker = "Runner.Worker"

// JobQuestion is the command that lists every process with its parent. Windows
// answers without a program, so only Unix asks it.
func JobQuestion() []string { return []string{"ps", "-e", "-o", "pid=,ppid=,comm="} }

// Process is one process of the machine.
type Process struct {
	ID, Parent int
	Name       string
}

// Snapshot is what the machine answered when it was asked for its processes.
// Whole says that the answer holds every process: a part of a list says
// nothing about the jobs of the machine.
type Snapshot struct {
	Processes []Process
	Whole     bool
}

// ReadProcesses reads what JobQuestion answered. A list that lacks the first
// process of the system, or a line that cannot be read, is a part of a list.
func ReadProcesses(list string, code int) Snapshot {
	var processes []Process
	for line := range strings.Lines(list) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) == 1 {
			return Snapshot{}
		}
		id, err := strconv.Atoi(fields[0])
		parent, parentErr := strconv.Atoi(fields[1])
		if err != nil || parentErr != nil {
			return Snapshot{}
		}
		processes = append(processes, Process{ID: id, Parent: parent, Name: strings.Join(fields[2:], " ")})
	}
	const first = 1
	whole := code == 0 && holds(processes, first)
	return Snapshot{Processes: processes, Whole: whole}
}

func holds(processes []Process, id int) bool {
	for _, p := range processes {
		if p.ID == id {
			return true
		}
	}
	return false
}

// Check says whether a job is running. A sweep that the hook at the end of a
// job started does not count that job: its steps are over, and its worker is
// an ancestor of self. Any other sweep counts it. A snapshot that is not whole,
// or that lacks the sweep itself, answers for nothing.
func Check(snapshot Snapshot, self int, jobEnd bool) cleanup.JobCheck {
	if !snapshot.Whole || !holds(snapshot.Processes, self) {
		return cleanup.Unknown
	}
	parents := map[int]int{}
	for _, p := range snapshot.Processes {
		parents[p.ID] = p.Parent
	}
	ancestors := map[int]bool{}
	if jobEnd {
		for id := self; !ancestors[id]; {
			ancestors[id] = true
			parent, known := parents[id]
			if !known {
				break
			}
			id = parent
		}
	}
	for _, p := range snapshot.Processes {
		if isWorker(p.Name) && !ancestors[p.ID] {
			return cleanup.Busy
		}
	}
	return cleanup.Idle
}

// isWorker reads the name that each system gives the process of a job.
func isWorker(name string) bool {
	return name == worker || name == worker+" <defunct>" || strings.EqualFold(name, worker+".exe")
}
