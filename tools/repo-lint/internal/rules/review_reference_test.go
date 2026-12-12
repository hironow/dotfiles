package rules

import "testing"

func TestReviewBundleReference(t *testing.T) {
	for _, tc := range []struct {
		name, skill, agent string
		missing, bad       bool
	}{
		{"same packaged file", "references/table.md", "skills/review-loop/references/table.md", false, false},
		{"skill link missing", "references/old.md", "skills/review-loop/references/table.md", false, true},
		{"missing from package", "references/table.md", "skills/review-loop/references/table.md", true, true},
		{"outside package", "../../../shared/table.md", "../shared/table.md", false, true},
		{"different packaged file", "references/other.md", "skills/review-loop/references/table.md", false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			refs := map[string]any{reviewDir + "skills/review-loop/references/other.md": "other"}
			if !tc.missing {
				refs[reviewDir+"skills/review-loop/references/table.md"] = "table"
			}
			in := Inputs{reviewSkill: "- [decision](" + tc.skill + ")", reviewAgent: "cat \"${CLAUDE_PLUGIN_ROOT}/" + tc.agent + "\"", reviewRefs: refs}
			if got := reviewBundleReference().Check(in); (len(got) > 0) != tc.bad {
				t.Fatalf("findings: %v", got)
			}
		})
	}
}
