package runner

import (
	"strconv"
	"strings"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
)

// worker is the process that a runner starts for each job.
const worker = "Runner.Worker"

// JobQuestion is the command that lists every process with its parent.
func JobQuestion() []string { return []string{"ps", "-e", "-o", "pid=,ppid=,comm="} }

type process struct {
	parent int
	name   string
}

// Check reads what that command answered. A sweep that the hook at the end of
// a job started does not count that job: its steps are over, and its worker is
// an ancestor of self. Any other sweep counts it.
func Check(list string, code, self int, jobEnd bool) cleanup.JobCheck {
	processes := readProcesses(list)
	const first = 1
	_, whole := processes[first]
	if _, here := processes[self]; code != 0 || !whole || !here {
		return cleanup.Unknown
	}
	if jobEnd {
		for id := self; processes[id].name != ""; {
			parent := processes[id].parent
			delete(processes, id)
			id = parent
		}
	}
	for _, p := range processes {
		if p.name == worker || p.name == worker+" <defunct>" {
			return cleanup.Busy
		}
	}
	return cleanup.Idle
}

// readProcesses returns nothing when it cannot read a line.
func readProcesses(list string) map[int]process {
	processes := map[int]process{}
	for line := range strings.Lines(list) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if len(fields) == 1 {
			return nil
		}
		id, err := strconv.Atoi(fields[0])
		parent, parentErr := strconv.Atoi(fields[1])
		if err != nil || parentErr != nil {
			return nil
		}
		processes[id] = process{parent: parent, name: strings.Join(fields[2:], " ")}
	}
	return processes
}
