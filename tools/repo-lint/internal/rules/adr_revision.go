package rules

import (
	"regexp"
)

// ADRRevision compares Git blobs. A missing proposal is a deletion, including
// the delete half of a rename. New records have no old blob to protect.
func ADRRevision(old, proposed string) bool {
	// The two metadata conventions in the ADR archive. Only the status line is
	// editable once adopted; do not discard the whole surrounding paragraph.
	adrStatus := regexp.MustCompile(`(?im)^(?:- )?\*\*status(?::\*\*|\*\*:)[ \t]*([^\r\n]+)`)

	adoptedStatus := regexp.MustCompile(`(?i)^(?:accepted|superseded|deprecated)\b`)

	before := adrStatus.FindStringSubmatchIndex(old)
	if before == nil || !adoptedStatus.MatchString(old[before[2]:before[3]]) {
		return true
	}
	after := adrStatus.FindStringSubmatchIndex(proposed)
	return after != nil && adoptedStatus.MatchString(proposed[after[2]:after[3]]) &&
		old[:before[0]] == proposed[:after[0]] && old[before[1]:] == proposed[after[1]:]
}
