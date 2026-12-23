package rules

import "testing"

func TestEveryRealRuleHasAnIDAReasonAndInputs(t *testing.T) {
	seen := map[string]bool{}
	for _, r := range All("linux", policyNow()) {
		if r.ID == "" || r.Why == "" || len(r.Inputs) == 0 || r.check == nil {
			t.Errorf("rule %q lacks an ID, a reason, inputs or a check", r.ID)
		}
		if seen[r.ID] {
			t.Errorf("rule %q is listed twice", r.ID)
		}
		seen[r.ID] = true
	}
}
