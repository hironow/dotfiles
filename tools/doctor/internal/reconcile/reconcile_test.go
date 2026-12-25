package reconcile_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
)

// step is about the first word of what is wrong.
func step(why string, commands ...[]string) reconcile.Step {
	thing, _, _ := strings.Cut(why, " ")
	return reconcile.Step{Thing: thing, Why: why, Commands: commands}
}

// replacement takes the old one away and then adds the new one.
func replacement(why string, remove, add []string) reconcile.Step {
	one := step(why, remove, add)
	one.Replaces = true
	return one
}

func TestACheckNamesEverythingOnceAndGoesOn(t *testing.T) {
	var outcome reconcile.Outcome
	outcome.Report([]reconcile.Step{step("a is missing"), step("b is missing"), step("a is missing")})
	if want := []string{"a is missing", "b is missing"}; !slices.Equal(outcome.Problems, want) {
		t.Errorf("problems = %q, want %q", outcome.Problems, want)
	}
	if outcome.Fixed != nil || outcome.Stopped() {
		t.Errorf("a check fixed %q, stopped = %v", outcome.Fixed, outcome.Stopped())
	}
}

func TestOnlyWhatThePlaceNoLongerShowsIsFixed(t *testing.T) {
	steps := []reconcile.Step{step("a is missing"), step("b is missing")}
	var done reconcile.Outcome
	done.Settle(steps, nil)
	if !slices.Equal(done.Fixed, []string{"a is missing", "b is missing"}) || done.Problems != nil || done.Stopped() {
		t.Errorf("everything done = %+v", done)
	}

	var half reconcile.Outcome
	half.Settle(steps, steps[1:])
	if !slices.Equal(half.Fixed, []string{"a is missing"}) || !slices.Equal(half.Problems, []string{"b is missing"}) || !half.Stopped() {
		t.Errorf("one step left = %+v", half)
	}
}

// A replacement removes first. When only that works, the thing is in another
// state than before and still not right.
func TestAThingThatWasOnlyRemovedIsNotFixed(t *testing.T) {
	remove, add := []string{"codex", "mcp", "remove", "x"}, []string{"codex", "mcp", "add", "x"}
	moved := replacement("x is at another URL", remove, add)
	var outcome reconcile.Outcome
	outcome.Failed(moved, add, machine.Answer{Found: true, ExitCode: 3, Stderr: "no network\nmore"})
	outcome.Settle([]reconcile.Step{moved, step("y is missing")}, []reconcile.Step{step("x is missing")})
	want := []string{"x is missing (`codex mcp add x` failed: exit 3: no network)"}
	if !slices.Equal(outcome.Problems, want) || !slices.Equal(outcome.Fixed, []string{"y is missing"}) || !outcome.Stopped() {
		t.Errorf("outcome = %+v, want the problems %q", outcome, want)
	}
}

// When the new one does not come, the network is mostly down. Going on would
// take away everything that is to be replaced.
func TestAfterALossNothingElseIsTakenAway(t *testing.T) {
	remove, add := []string{"codex", "mcp", "remove", "x"}, []string{"codex", "mcp", "add", "x"}
	x, y, z := replacement("x is old", remove, add), replacement("y is old", nil, nil), step("z is missing", add)
	refused := machine.Answer{Found: true, ExitCode: 1, Stderr: "no"}

	var outcome reconcile.Outcome
	outcome.Failed(z, add, refused) // nothing was lost
	outcome.Failed(x, remove, refused)
	if outcome.Leaves(y) || outcome.Leaves(z) {
		t.Errorf("nothing was lost, and still %+v leaves something", outcome)
	}
	outcome.Failed(x, add, refused)
	if !outcome.Leaves(y) || outcome.Leaves(z) {
		t.Errorf("x is lost, and %+v leaves y: %v, z: %v", outcome, outcome.Leaves(y), outcome.Leaves(z))
	}
	outcome.Settle([]reconcile.Step{x, y, z}, []reconcile.Step{step("x is missing"), y})
	want := []string{"x is missing (`codex mcp add x` failed: exit 1: no)", "y is old (left as it is, because the new x did not come)"}
	if !slices.Equal(outcome.Problems, want) || !slices.Equal(outcome.Fixed, []string{"z is missing"}) {
		t.Errorf("outcome = %+v, want the problems %q", outcome, want)
	}
	if outcome.Leaves(y) {
		t.Error("the place was read again, and the loss still counts")
	}
}

func TestACommandThatComplainsAndWorksIsFine(t *testing.T) {
	add := []string{"codex", "mcp", "add", "x"}
	moved := replacement("x is at another URL", []string{"codex", "mcp", "remove", "x"}, add)

	var fine reconcile.Outcome
	fine.Failed(moved, add, machine.Answer{Found: true, ExitCode: 1})
	fine.Settle([]reconcile.Step{moved}, nil)
	if !slices.Equal(fine.Fixed, []string{"x is at another URL"}) || fine.Problems != nil {
		t.Errorf("outcome = %+v, want it fixed", fine)
	}
}

func TestAPlaceThatCannotBeReadStopsTheRunThere(t *testing.T) {
	var outcome reconcile.Outcome
	outcome.Unreadable(errors.New("no such list"))
	if !outcome.Stopped() || !slices.Equal(outcome.Problems, []string{"no such list"}) {
		t.Errorf("outcome = %+v", outcome)
	}
	outcome.Settle([]reconcile.Step{step("a")}, nil)
	if !outcome.Stopped() {
		t.Error("a later step made the unreadable place readable")
	}
}
