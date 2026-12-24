package rules

import (
	"strings"
	"testing"
)

func TestDecisionFields(t *testing.T) {
	const file = "docs/adr/0104-probe.md"
	const header = "**ID:** ADR-0104\n**Title:** Probe\n**Status:** Proposed\n**Author:** Author\n**Author-contact:** @author\n**Decision-maker:** Owner\n**Decision-maker-contact:** @owner\n**Deadline:** 2027-01-01\n**Consultation-trace:** open PR\n"
	const pending = "## Quick reference (pending approval)\n| ADR-0104 | choose | tech | A | @author | O | @owner | 2027-01-01 | Proposed | https://github.com/hironow/dotfiles/pull/800 | - | note | [source](adr/0104-probe.md) |\n"
	decided := strings.NewReplacer("Proposed", "Accepted", "Deadline", "Decided-date").Replace(header)
	const log = "## Decision log\n| ADR-0104 | chose | Accepted | A | @author | O | @owner | 2027-01-01 | https://github.com/hironow/dotfiles/pull/800 | note | [source](adr/0104-probe.md) |\n"
	for _, tc := range []struct {
		name, old, next, queue string
		bad                    bool
	}{{"pending", "", header, pending, false}, {"missing row", "", header, "", true}, {"no public PR", "", header, strings.Replace(pending, "https://github.com/hironow/dotfiles/pull/800", "TBD", 1), true}, {"public issue", "", header, strings.Replace(pending, "/pull/800", "/issues/800", 1), false}, {"another repository's issue", "", header, strings.Replace(pending, "dotfiles/pull/800", "skills/issues/800", 1), true}, {"empty author contact", "", strings.Replace(header, "@author", "", 1), pending, true}, {"invalid date", "", strings.Replace(header, "2027-01-01", "2027-02-30", 1), pending, true}, {"decision", header, decided, log, false}, {"decision left pending", header, decided, pending, true}, {"duplicate", header, decided, log + log, true}, {"wrong target", header, decided, strings.Replace(log, "probe.md", "other.md", 1), true}} {
		t.Run(tc.name, func(t *testing.T) {
			if err := DecisionFields(file, tc.old, tc.next, tc.queue); (err != nil) != tc.bad {
				t.Fatal(err)
			}
		})
	}
	replace := strings.NewReplacer("ADR-0104", "PDR-0001", "adr/0104-", "pdr/0001-")
	if err := DecisionFields(replace.Replace(file), "", replace.Replace(header), replace.Replace(pending)); err != nil {
		t.Fatal(err)
	}
}

func TestDecisionFieldsNamesTheMismatchedColumn(t *testing.T) {
	const file = "docs/adr/0104-probe.md"
	const header = "**ID:** ADR-0104\n**Title:** Probe\n**Status:** Proposed\n**Author:** Author\n**Author-contact:** @author\n**Decision-maker:** Owner\n**Decision-maker-contact:** @owner\n**Deadline:** 2027-01-01\n**Consultation-trace:** open PR\n"
	const pending = "## Quick reference (pending approval)\n| ADR-0104 | choose | tech | A | @author | O | @owner | 2027-01-01 | Proposed | https://github.com/hironow/dotfiles/pull/800 | - | note | [source](adr/0104-probe.md) |\n"
	for _, tc := range []struct{ name, queue, want string }{
		{"author contact", strings.Replace(pending, "@author", "@other", 1), "contacts, date or public consultation PR"},
		{"date", strings.Replace(pending, "2027-01-01", "2027-01-02", 1), "contacts, date or public consultation PR"},
		{"column count", strings.Replace(pending, " | [source](adr/0104-probe.md)", "", 1), "columns"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := DecisionFields(file, "", header, tc.queue)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want %q, got %v", tc.want, err)
			}
		})
	}
}
