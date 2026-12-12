package rules

import (
	"fmt"
	"path"
	"strings"
)

// DecisionCompanions selects changed tables whose rows can affect an unchanged record.
func DecisionCompanions(changed []string) []string {
	var files []string
	for _, file := range changed {
		if _, ok := decisionTable(file); ok {
			files = append(files, file)
		}
	}
	return files
}

func decisionTable(file string) (string, bool) {
	switch file {
	case decisionQueue:
		return "", true
	case adrIndex:
		return "ADR", true
	case "docs/pdr/README.md":
		return "PDR", true
	}
	return "", false
}

// PlanDecisionChecks maps each affected record to whether its queue row must be
// validated in full, even when the record body itself did not change.
func PlanDecisionChecks(changed []string, members map[string]bool, before, after map[string]string) map[string]bool {
	ids := map[string]string{}
	for file := range members {
		if id := DecisionID(file); id != "" {
			ids[id] = file
		}
	}
	checks := map[string]bool{}
	for _, file := range changed {
		kind, table := decisionTable(file)
		if !table {
			if strings.HasSuffix(file, ".md") {
				if _, exists := checks[file]; !exists {
					checks[file] = false
				}
			}
			continue
		}
		for id := range ChangedDecisionRows(before[file], after[file], kind) {
			if record := ids[id]; record != "" {
				checks[record] = checks[record] || file == decisionQueue
			}
		}
	}
	return checks
}

// DecisionCheckIndex is empty for deletions and records without a modern ID.
func DecisionCheckIndex(file string, exists bool) string {
	if !exists || DecisionID(file) == "" {
		return ""
	}
	return path.Join(path.Dir(file), "README.md")
}

// CheckDecisionRecord returns one record's revision findings and, when the
// record needs an index, its index findings, in that order. The shell only
// supplies the blobs the core asked for: an index that is absent from the
// commit arrives as an empty string and still fails the row check.
func CheckDecisionRecord(r RecordRevision, index string) []string {
	findings := CheckRecordRevision(r)
	if DecisionCheckIndex(r.File, r.Exists) != "" {
		if err := DecisionIndex(r.File, r.After, index); err != nil {
			findings = append(findings, fmt.Sprintf("%s: %v", r.File, err))
		}
	}
	return findings
}

type RecordRevision struct {
	File, Before, After, Queue string
	Existed, Exists, Strict    bool
}

func CheckRecordRevision(r RecordRevision) []string {
	var findings []string
	if !ADRRevision(r.Before, r.After) {
		findings = append(findings, r.File+": adopted record may change only its status line")
	}
	if !r.Exists {
		return findings
	}
	if DecisionID(r.File) == "" {
		if !r.Existed {
			findings = append(findings, r.File+": new record requires a post-adoption ADR or PDR ID")
		}
		return findings
	}
	old := r.Before
	if r.Strict {
		old = ""
	}
	if err := DecisionFields(r.File, old, r.After, r.Queue); err != nil {
		findings = append(findings, fmt.Sprintf("%s: %v", r.File, err))
	}
	return findings
}
