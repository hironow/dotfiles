// Package reconcile holds how one place of an agent -- a Claude home, or the
// registry of another agent -- is brought to what dotfiles declares: what is
// wrong there, the commands that put it right, and what is left afterwards.
//
// The package is pure: values in, values out. The shell reads the place,
// runs the commands, and reads the place again before anything counts as
// fixed.
package reconcile

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

// Step puts one thing right.
type Step struct {
	// Why is what is wrong until the step was carried out.
	Why string
	// Commands run in this order. After one that failed the next ones do
	// not run.
	Commands [][]string
}

// Outcome is what a run found in one place.
type Outcome struct {
	Fixed    []string
	Problems []string
	stopped  bool
	failures map[string]string
}

// Wrong adds problems, each of them once.
func (o *Outcome) Wrong(problems ...string) {
	for _, problem := range problems {
		if !slices.Contains(o.Problems, problem) {
			o.Problems = append(o.Problems, problem)
		}
	}
}

// Unreadable says that the place could not be read. It is then neither right
// nor wrong, and nothing more is done to it.
func (o *Outcome) Unreadable(err error) {
	o.Wrong(err.Error())
	o.stopped = true
}

// Report takes the steps of a check: nothing was carried out.
func (o *Outcome) Report(steps []Step) {
	for _, step := range steps {
		o.Wrong(step.Why)
	}
}

// Failed says that a command of a step did not work. Whether the step is
// still open is decided once the place was read again.
func (o *Outcome) Failed(step Step, command []string, answer machine.Answer) {
	if o.failures == nil {
		o.failures = map[string]string{}
	}
	o.failures[step.Why] = fmt.Sprintf(" (`%s` failed: %s)", strings.Join(command, " "), answer.Failure())
}

// Settle compares the steps with what is still left after they were carried
// out. Only what the place itself no longer shows is fixed.
func (o *Outcome) Settle(steps, left []Step) {
	var open []string
	for _, step := range left {
		open = append(open, step.Why)
		o.Wrong(step.Why + o.failures[step.Why])
	}
	for _, step := range steps {
		if !slices.Contains(open, step.Why) {
			o.Fixed = append(o.Fixed, step.Why)
		}
	}
	o.stopped = o.stopped || len(left) > 0
}

// Stopped says that what comes next would build on something that is not
// there.
func (o *Outcome) Stopped() bool { return o.stopped }
