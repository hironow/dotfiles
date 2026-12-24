package status

import (
	"strings"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
)

// listener is the program that waits for a job of this machine.
const listener = "Runner.Listener"

// Listeners counts the processes that wait for a job. Two of them mean that
// one was started outside the service.
func Listeners(names []string) (found int) {
	for _, name := range names {
		if name == listener || strings.EqualFold(name, listener+".exe") {
			found++
		}
	}
	return found
}

// Refused says that one log carries the sentence with which the runner refused
// the hook. One log at a time: a worker writes close to a megabyte, and a
// machine keeps tens of them.
func Refused(log, refusal string) bool { return strings.Contains(log, refusal) }

// JobLogs names the logs of the jobs that ran after the hook was last set.
// An older job proves nothing about the hook, because a repair came after it.
func JobLogs(entries []runner.Entry, after time.Time) (names []string) {
	for _, entry := range entries {
		if entry.Kind != runner.File || !entry.Changed.After(after) {
			continue
		}
		if strings.HasPrefix(entry.Name, "Worker_") && strings.HasSuffix(entry.Name, ".log") {
			names = append(names, entry.Name)
		}
	}
	return names
}
