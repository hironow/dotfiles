package reconcile_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
)

func step(why string, commands ...[]string) reconcile.Step {
	return reconcile.Step{Why: why, Commands: commands}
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

func TestAFailedCommandExplainsWhatIsLeft(t *testing.T) {
	remove, add := []string{"codex", "mcp", "remove", "x"}, []string{"codex", "mcp", "add", "x"}
	moved := step("x at another URL", remove, add)
	var outcome reconcile.Outcome
	outcome.Failed(moved, add, machine.Answer{Found: true, ExitCode: 3, Stderr: "no network\nmore"})
	outcome.Settle([]reconcile.Step{moved}, []reconcile.Step{step("x is missing"), moved})
	want := []string{"x is missing", "x at another URL (`codex mcp add x` failed: exit 3: no network)"}
	if !slices.Equal(outcome.Problems, want) || outcome.Fixed != nil {
		t.Errorf("outcome = %+v, want the problems %q", outcome, want)
	}

	// The command complained, and still did its work.
	var fine reconcile.Outcome
	fine.Failed(moved, add, machine.Answer{Found: true, ExitCode: 1})
	fine.Settle([]reconcile.Step{moved}, nil)
	if !slices.Equal(fine.Fixed, []string{"x at another URL"}) || fine.Problems != nil {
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
