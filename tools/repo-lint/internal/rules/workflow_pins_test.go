package rules

import (
	"strings"
	"testing"
)

// workflowPinsCheck runs the pin rule on one uses entry, shaped as the
// WorkflowUses loader decodes it.
func workflowPinsCheck(entry map[string]any) []Finding {
	const path = ".github/workflows/fixture.yaml"
	return workflowActionPins().Check(Inputs{".github/workflows/*.yaml": map[string]any{path: []any{entry}}})
}

func TestWorkflowActionPins(t *testing.T) {
	sha := strings.Repeat("a", 40)
	entry := func(ref, version, flowVersion string, line, parentLine float64) map[string]any {
		return map[string]any{"action": ref, "version": version, "flowVersion": flowVersion, "line": line, "parentLine": parentLine}
	}
	for _, tc := range []struct {
		name  string
		entry map[string]any
		bad   bool
	}{
		{"pinned with an inline version", entry("owner/action@"+sha, "v1.2.3", "", 3, 3), false},
		{"the flow comment is used only without an inline version", entry("owner/action@"+sha, "", "v1.2.3", 3, 3), false},
		{"an inline version is not replaced by the flow comment", entry("owner/action@"+sha, "v1.2.3", "v1", 3, 3), false},
		{"a version on the parent line is not the entry's", entry("owner/action@"+sha, "", "v1.2.3", 3, 4), true},
		{"a pin without any version label", entry("owner/action@"+sha, "", "", 3, 4), true},
		{"a moving ref", entry("owner/action@main", "v1.2.3", "", 3, 3), true},
		{"a local action", entry("./.github/actions/test", "", "", 3, 3), false},
		{"a docker action", entry("docker://alpine:3.21", "", "", 3, 3), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := workflowPinsCheck(tc.entry); (len(got) > 0) != tc.bad {
				t.Fatalf("findings: %v", got)
			}
		})
	}
}
