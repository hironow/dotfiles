package rules

import (
	"strings"
	"testing"
)

func TestInstructionCount(t *testing.T) {
	for _, c := range []struct {
		name, text string
		want       int
	}{
		{"dash, star and numbers", "- one\n* two\n1. three\n12. four\nprose line\n# heading\n", 4},
		{"nested items", "- top\n  - nested\n", 2},
		{"a marker needs text after it", "-\n-x\n1.\n1.x\n---\n", 0},
		{"tables and prose", "| a | b |\n|---|---|\n| x | y |\nplain prose\n", 0},
		{"fenced code", "- real\n```sh\n- not an instruction\n```\n- real too\n", 2},
		{"indented fence", "- real\n  ```sh\n  - not an instruction\n  ```\n- real too\n", 2},
		{"a fence hides a comment start", "```\n<!--\n```\n- real\n", 1},
		{"comment block", "<!--\n- commented out\n- this too\n-->\n- real\n", 1},
		{"a comment hides a fence", "<!--\n```\n-->\n- real\n", 1},
		{"inline comments", "- also <!-- note --> and <!-- note -->\n<!-- x -->- after\n", 2},
		{"a comment that opens on an item", "- real <!-- opens\n- hidden\n--> - same line\n- real\n", 2},
		{"empty", "", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := instructionCount(c.text); got != c.want {
				t.Errorf("instructionCount(%q) = %d, want %d", c.text, got, c.want)
			}
		})
	}
}

func TestInstructionBudgetCapsTheSumOfTheAlwaysLoadedFiles(t *testing.T) {
	items := func(n int) string { return strings.Repeat("- item\n", n) }
	runCases(t, instructionBudget(), func() Inputs {
		return Inputs{"ROOT_AGENTS.md": items(30), "ROOT_CLAUDE.md": items(10)}
	}, []ruleCase{
		{"one item over", func(in Inputs) { in["ROOT_CLAUDE.md"] = items(11) }, "41 list items (ROOT_AGENTS.md 30, ROOT_CLAUDE.md 11), over the budget of 40"},
	})
}
