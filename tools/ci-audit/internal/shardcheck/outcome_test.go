package shardcheck

import "testing"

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
