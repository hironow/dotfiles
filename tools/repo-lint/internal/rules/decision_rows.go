package rules

import (
	"fmt"
	"maps"
	"regexp"
	"strings"
)

// DecisionID excludes indexes and pre-queue ADRs; PDR numbering is independent.
func DecisionID(file string) string {
	recordPath := newRecordPath()

	m := recordPath.FindStringSubmatch(file)
	if m == nil || (m[1] == "adr" && m[2] < "0051") {
		return ""
	}
	return strings.ToUpper(m[1]) + "-" + m[2]
}

func queueRows(text string) map[string]string {
	queueID := newQueueID()

	rows := map[string]string{}
	section := ""
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "## ") {
			section = line
		}
		if id := queueID.FindStringSubmatch(line); id != nil {
			rows[id[1]] += section + "\n" + line + "\n"
		}
	}
	return rows
}

func indexRows(text, kind string) map[string]string {
	indexRow := newIndexRow()

	rows := map[string]string{}
	_, body, ok := strings.Cut("\n"+text, "\n## Index\n")
	if !ok {
		return rows
	}
	body, _, _ = strings.Cut(body, "\n## ")
	for line := range strings.SplitSeq(body, "\n") {
		m := indexRow.FindStringSubmatch(line)
		if m != nil {
			rows[kind+"-"+m[1]] += line + "\n"
		}
	}
	return rows
}

// ChangedDecisionRows includes removals and section moves, not untouched legacy rows.
func ChangedDecisionRows(old, next, kind string) map[string]bool {
	parse := queueRows
	if kind != "" {
		parse = func(s string) map[string]string { return indexRows(s, kind) }
	}
	a, b := parse(old), parse(next)
	out := map[string]bool{}
	for id := range maps.Keys(a) {
		if a[id] != b[id] {
			out[id] = true
		}
	}
	for id := range maps.Keys(b) {
		if a[id] != b[id] {
			out[id] = true
		}
	}
	return out
}

func newFirstState() *regexp.Regexp {
	return regexp.MustCompile(`(?i)^(accepted|proposed|withdrawn|superseded|deprecated)\b`)
}

func DecisionIndex(file, record, index string) error {
	firstState := newFirstState()

	indexRow := newIndexRow()

	id := DecisionID(file)
	if id == "" {
		return nil
	}
	row := strings.TrimSpace(indexRows(index, id[:3])[id])
	if row == "" || strings.Contains(row, "\n") {
		return fmt.Errorf("%s needs exactly one index row", id)
	}
	m := indexRow.FindStringSubmatchIndex(row)
	state, _, _ := strings.Cut(row[m[1]:], "|")
	want := firstState.FindString(decisionHeader(record)["status"])
	if want == "" || !strings.EqualFold(firstState.FindString(strings.TrimSpace(state)), want) || strings.TrimPrefix(file, "docs/"+strings.ToLower(id[:3])+"/") != row[m[4]:m[5]] {
		return fmt.Errorf("%s index status or link disagrees with record", id)
	}
	return nil
}
