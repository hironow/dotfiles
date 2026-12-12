package shardcheck

import (
	"math"
	"testing"
)

func TestImbalanceKeepsZeroFloorForNegativeTimings(t *testing.T) {
	got := imbalance(map[string]float64{"a": math.Copysign(0, -1), "b": -1})
	if got != 0 || !math.Signbit(got) {
		t.Fatalf("zero floor divided by a negative mean: got %v, want -0", got)
	}
}

func TestOutcomePrecedence(t *testing.T) {
	marked := &struct{}{}
	for _, tc := range []struct {
		elements OutcomeElements
		want     string
	}{
		{OutcomeElements{}, "passed"},
		{OutcomeElements{Skipped: marked}, "skipped"},
		{OutcomeElements{Error: marked, Skipped: marked}, "error"},
		{OutcomeElements{Failure: marked, Error: marked, Skipped: marked}, "failed"},
	} {
		if got := tc.elements.Outcome(); got != tc.want {
			t.Errorf("outcome %q want %q", got, tc.want)
		}
	}
}
