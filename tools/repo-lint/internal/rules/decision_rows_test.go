package rules

import "testing"

func TestDecisionIDKeepsTheAdoptionBoundary(t *testing.T) {
	for file, want := range map[string]string{
		"docs/adr/0050-before.md": "before ADR-0051 is pre-queue",
		"docs/adr/0051-first.md":  "ADR-0051",
		"docs/pdr/0001-any.md":    "PDR-0001",
		"docs/adr/README.md":      "an index is not a record",
	} {
		got := DecisionID(file)
		if want == "before ADR-0051 is pre-queue" || want == "an index is not a record" {
			if got != "" {
				t.Errorf("DecisionID(%q) = %q, want none", file, got)
			}
			continue
		}
		if got != want {
			t.Errorf("DecisionID(%q) = %q, want %q", file, got, want)
		}
	}
}

func TestChangedDecisionRowsIsEmptyForUnchangedRows(t *testing.T) {
	const queue = "| ADR-0104 | one | [source](adr/0104-one.md) |\n"
	if got := ChangedDecisionRows(queue, queue, ""); len(got) != 0 {
		t.Fatalf("unchanged queue reported %v", got)
	}
	if got := ChangedDecisionRows(queue, "", ""); !got["ADR-0104"] {
		t.Fatalf("removed row not reported: %v", got)
	}
}

// A row that moved to another section changed: the section decides what the
// queue asks of the row, so the record is read again.
func TestChangedDecisionRowsSeesASectionMove(t *testing.T) {
	const row = "| ADR-0104 | one | [source](adr/0104-one.md) |\n"
	before := "## Waiting\n" + row
	after := "## Decided\n" + row
	if got := ChangedDecisionRows(before, after, ""); !got["ADR-0104"] {
		t.Fatalf("a row that moved between sections reported %v", got)
	}
}
