package rules

import (
	"regexp"
	"strings"
)

const (
	adrIndex      = "docs/adr/README.md"
	adrFiles      = "docs/adr/*.md"
	decisionQueue = "docs/decision-queue.md"
)

func newIndexRow() *regexp.Regexp {
	return regexp.MustCompile(`^\|\s*([0-9]{4})\s*\|\s*\[.*?\]\((?:\./)?([^)/]+\.md)\)\s*\|`)
}

func newQueueID() *regexp.Regexp { return regexp.MustCompile(`^\|\s*((?:ADR|PDR)-[0-9]{4})\s*\|`) }

func adrInventory() Rule {
	indexRow := newIndexRow()

	adrName := regexp.MustCompile(`^([0-9]{4})-[a-z0-9]+(?:-[a-z0-9]+)*\.md$`)
	const id = "adr-index-and-queue-targets"
	return Rule{ID: id, Why: "the ADR index identifies each tracked record, and queue source links resolve to the row's own record", Inputs: []Input{
		{Path: adrIndex, Format: Text}, {Path: decisionQueue, Format: Text}, {Path: adrFiles, Format: TrackedPaths, Glob: true}, {Path: "docs/pdr/*.md", Format: TrackedPaths, Glob: true},
	}, check: func(in Inputs) []Finding {
		r := &report{rule: id, path: adrIndex}
		names := map[string]string{}
		files, _ := in[adrFiles].([]string)
		for _, file := range files {
			if file == adrIndex {
				continue
			}
			name := strings.TrimPrefix(file, "docs/adr/")
			m := adrName.FindStringSubmatch(name)
			if m == nil {
				r.addAt(file, "expected NNNN-lowercase-title.md")
				continue
			}
			if prev, ok := names[m[1]]; ok {
				r.addAt(file, "ADR %s is also used by %s", m[1], prev)
			}
			names[m[1]] = name
		}
		seen := map[string]bool{}
		index, _ := in[adrIndex].(string)
		_, section, ok := strings.Cut("\n"+index, "\n## Index\n")
		if !ok {
			r.add("missing Index section")
		}
		section, _, _ = strings.Cut(section, "\n## ")
		for line := range strings.SplitSeq(section, "\n") {
			if !strings.HasPrefix(line, "|") {
				continue
			}
			cell, _, _ := strings.Cut(line[1:], "|")
			if cell = strings.TrimSpace(cell); cell == "#" || strings.Trim(cell, "-: ") == "" {
				continue
			}
			m := indexRow.FindStringSubmatch(line)
			if m == nil {
				r.add("malformed index row %q", cell)
				continue
			}
			if seen[m[1]] || names[m[1]] != m[2] {
				r.add("duplicate or incorrect target for %s: %s", m[1], m[2])
			}
			seen[m[1]] = true
		}
		for number, name := range names {
			if !seen[number] {
				r.add("no index row for %s", name)
			}
		}
		checkQueueInventory(r, in, names)
		return r.out
	}}
}

func checkQueueInventory(r *report, in Inputs, names map[string]string) {
	queueID := newQueueID()

	queueTarget := regexp.MustCompile(`\|\s*\[[^]]+\]\((?:\./)?((?:adr|pdr)/[^)/]+\.md)\)\s*\|\s*$`)

	recordPath := newRecordPath()

	records := map[string]string{}
	for number, name := range names {
		records["ADR-"+number] = "adr/" + name
	}
	pdrs, _ := in["docs/pdr/*.md"].([]string)
	for _, file := range pdrs {
		if file == "docs/pdr/README.md" {
			continue
		}
		parts := recordPath.FindStringSubmatch(file)
		if parts == nil {
			r.addAt(file, "invalid PDR filename")
			continue
		}
		id := "PDR-" + parts[2]
		if records[id] != "" {
			r.addAt(file, "duplicate %s", id)
		}
		records[id] = strings.TrimPrefix(file, "docs/")
	}
	queued := map[string]bool{}
	queue, _ := in[decisionQueue].(string)
	for line := range strings.SplitSeq(queue, "\n") {
		line = strings.TrimSpace(line)
		cell := strings.TrimSpace(strings.TrimPrefix(line, "|"))
		if !strings.HasPrefix(cell, "ADR-") && !strings.HasPrefix(cell, "PDR-") {
			continue
		}
		row, link := queueID.FindStringSubmatch(line), queueTarget.FindStringSubmatch(line)
		if row != nil {
			if queued[row[1]] {
				r.addAt(decisionQueue, "duplicate queue row for %s", row[1])
			}
			queued[row[1]] = true
		}
		if row == nil || link == nil || records[row[1]] != link[1] {
			r.addAt(decisionQueue, "invalid ADR ID or mismatched source in %.16s", line)
		}
	}
	for id := range records {
		if !queued[id] && (strings.HasPrefix(id, "PDR-") || id >= "ADR-0051") {
			r.addAt(decisionQueue, "missing queue row for %s", id)
		}
	}
}
