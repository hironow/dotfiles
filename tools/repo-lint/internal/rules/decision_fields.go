package rules

import (
	"fmt"
	"regexp"
	"strings"
	"time"
)

func newRecordPath() *regexp.Regexp {
	return regexp.MustCompile(`^docs/(adr|pdr)/([0-9]{4})-[a-z0-9-]+\.md$`)
}

func decisionHeader(text string) map[string]string {
	recordField := regexp.MustCompile(`(?im)^(?:- )?\*\*([a-z-]+)(?::\*\*|\*\*:)[ \t]*([^\r\n]*)$`)

	text, _, _ = strings.Cut(text, "\n## ")
	fields := map[string]string{}
	for _, m := range recordField.FindAllStringSubmatch(text, -1) {
		fields[strings.ToLower(m[1])] = strings.TrimSpace(m[2])
	}
	return fields
}

// DecisionFields governs new records and decisions on proposals. Do not force a
// retrospective rewrite of the log (including rows predating the URL convention).
func DecisionFields(file, old, next, queue string) error {
	firstState := newFirstState()

	publicTrace := regexp.MustCompile(`https://github\.com/hironow/dotfiles/(?:pull|issues)/[1-9][0-9]*(?:[)#/[:space:]]|$)`)

	recordPath := newRecordPath()

	parts := recordPath.FindStringSubmatch(file)
	if parts == nil {
		return fmt.Errorf("invalid decision record filename: %s", file)
	}
	header := decisionHeader(next)
	prior := decisionHeader(old)
	if old != "" && !strings.EqualFold(prior["status"], "Proposed") {
		return nil
	}
	id := strings.ToUpper(parts[1]) + "-" + parts[2]
	if header["id"] != id {
		return fmt.Errorf("expected header ID %s", id)
	}
	for _, key := range []string{"title", "author", "author-contact", "decision-maker", "decision-maker-contact", "consultation-trace", "status"} {
		if header[key] == "" {
			return fmt.Errorf("%s missing %s", id, key)
		}
	}
	status := strings.ToLower(firstState.FindString(header["status"]))
	pending := status == "proposed"
	switch status {
	case "proposed", "accepted", "withdrawn", "deprecated", "superseded":
	default:
		return fmt.Errorf("%s unknown status %s", id, status)
	}
	dateKey := "decided-date"
	if pending {
		dateKey = "deadline"
	}
	if _, err := time.Parse("2006-01-02", header[dateKey]); err != nil {
		return fmt.Errorf("%s missing or invalid %s", id, dateKey)
	}
	section := ""
	found := 0
	for line := range strings.SplitSeq(queue, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "## ") {
			section = strings.TrimPrefix(line, "## ")
			continue
		}
		if !strings.HasPrefix(line, "|") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if cells[0] != id {
			continue
		}
		found++
		count := 11
		trace := 8
		wantSection := "Decision log"
		if pending {
			count = 13
			trace = 9
			wantSection = "Quick reference (pending approval)"
		}
		if section != wantSection || len(cells) != count {
			return fmt.Errorf("%s row must be in %s with %d columns", id, wantSection, count)
		}
		if cells[4] != header["author-contact"] || cells[6] != header["decision-maker-contact"] || cells[7] != header[dateKey] || !publicTrace.MatchString(cells[trace]) {
			return fmt.Errorf("%s queue contacts, date or public consultation PR or issue missing or inconsistent", id)
		}
		if !strings.HasSuffix(cells[count-1], "("+strings.TrimPrefix(file, "docs/")+")") {
			return fmt.Errorf("%s queue source does not match record", id)
		}
	}
	if found != 1 {
		return fmt.Errorf("%s requires one queue row, found %d", id, found)
	}
	return nil
}
