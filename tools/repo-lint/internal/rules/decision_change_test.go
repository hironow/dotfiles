package rules

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

func TestCheckDecisionRecordOrdersRevisionThenIndexFindings(t *testing.T) {
	const file = "docs/adr/0104-one.md"
	const head = "**ID:** ADR-0104\n**Title:** R\n**Status:** Accepted\n**Author:** A\n**Author-contact:** @a\n**Decision-maker:** B\n**Decision-maker-contact:** @b\n**Consultation-trace:** PR\n**Decided-date:** 2027-01-02\n"
	// The adopted record's body changed beyond its status line, and the index
	// row kept the proposal state: both validators must report, revision first.
	const before, after = head, head + "Extra body text.\n"
	const index = "## Index\n| 0104 | [R](./0104-one.md) | Proposed |\n"
	got := CheckDecisionRecord(RecordRevision{File: file, Before: before, After: after, Queue: "", Existed: true, Exists: true}, index)
	want := []string{
		file + ": adopted record may change only its status line",
		file + ": ADR-0104 index status or link disagrees with record",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	// The same valid record passes both.
	accepted := "## Index\n| 0104 | [R](./0104-one.md) | Accepted |\n"
	if got := CheckDecisionRecord(RecordRevision{File: file, Before: before, After: before, Queue: "", Existed: true, Exists: true}, accepted); len(got) != 0 {
		t.Fatalf("valid record: %v", got)
	}
	// An index that is absent from the commit arrives empty and still fails.
	if got := CheckDecisionRecord(RecordRevision{File: file, Before: before, After: before, Queue: "", Existed: true, Exists: true}, ""); len(got) != 1 || !strings.Contains(got[0], "needs exactly one index row") {
		t.Fatalf("absent index: %v", got)
	}
	// A deletion and a pre-queue record ask for no index.
	const proposed = "**ID:** ADR-0105\n**Status:** Proposed\n"
	deleted := CheckDecisionRecord(RecordRevision{File: file, Before: proposed, After: "", Queue: "", Existed: true}, accepted)
	legacy := CheckDecisionRecord(RecordRevision{File: "docs/adr/0010-old.md", Before: "x", After: "x", Queue: "", Existed: true, Exists: true}, "")
	if len(deleted)+len(legacy) != 0 {
		t.Fatalf("deletion %v, legacy %v", deleted, legacy)
	}
}

func TestPlanDecisionChecksPreservesQueueStrictness(t *testing.T) {
	const record = "docs/adr/0104-one.md"
	const legacy = "docs/adr/0010-legacy.md"
	const other = "docs/pdr/0104-other.md"
	const index = "docs/adr/README.md"
	const queue = "docs/decision-queue.md"
	members := map[string]bool{record: true, other: true, legacy: true}
	a := map[string]string{index: "## Index\n| 0104 | [R](./0104-one.md) | Proposed |\n", queue: "## Decision log\n| ADR-0104 | old |\n"}
	b := map[string]string{index: "## Index\n| 0104 | [R](./0104-one.md) | Accepted |\n", queue: "## Decision log\n| ADR-0104 | new |\n"}
	for _, tc := range []struct {
		changed []string
		want    map[string]bool
	}{
		{[]string{index}, map[string]bool{record: false}},
		{[]string{queue, index, record}, map[string]bool{record: true}},
		{[]string{record, index, queue}, map[string]bool{record: true}},
		{[]string{legacy, "docs/adr/meta.json"}, map[string]bool{legacy: false}},
	} {
		if got := PlanDecisionChecks(tc.changed, members, a, b); !maps.Equal(got, tc.want) {
			t.Errorf("%v: got %v want %v", tc.changed, got, tc.want)
		}
	}
}

func TestCheckRecordRevisionReportsQueueFieldsForAnAdoptedRecord(t *testing.T) {
	const file = "docs/adr/0104-one.md"
	const proposed = "**ID:** ADR-0104\n**Title:** R\n**Status:** Proposed\n**Author:** A\n**Author-contact:** @a\n**Decision-maker:** B\n**Decision-maker-contact:** @b\n**Consultation-trace:** PR\n**Deadline:** 2027-01-02\n"
	const accepted = "**ID:** ADR-0104\n**Title:** R\n**Status:** Accepted\n**Author:** A\n**Author-contact:** @a\n**Decision-maker:** B\n**Decision-maker-contact:** @b\n**Consultation-trace:** PR\n**Decided-date:** 2027-01-02\n"
	got := CheckRecordRevision(RecordRevision{File: file, Before: proposed, After: accepted, Queue: "", Existed: true, Exists: true})
	if len(got) != 1 || !strings.Contains(got[0], "requires one queue row") {
		t.Fatalf("adopted record without a queue row: %v", got)
	}
}

// DecisionCompanions keeps the tables among the changed files, and only them.
func TestDecisionCompanionsKeepsTheTablesAlone(t *testing.T) {
	changed := []string{"README.md", decisionQueue, "docs/adr/0104-one.md", adrIndex, "docs/pdr/README.md"}
	want := []string{decisionQueue, adrIndex, "docs/pdr/README.md"}
	if got := DecisionCompanions(changed); !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
