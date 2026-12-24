package main

import (
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
)

// listLimit is the time that the list of the processes gets.
const listLimit = 30 * time.Second

// askProcesses lists the processes with the program that every Unix has.
func askProcesses(p programs) runner.Snapshot {
	question := runner.JobQuestion()
	out, _, code := p.Output(listLimit, question[0], question[1:]...)
	return runner.ReadProcesses(out, code)
}
