package rules

import (
	"fmt"
	"regexp"
	"strings"
)

// instructionBudget: an agent follows a short instruction file better than a
// long one. List items stand in for instructions, so the number is a proxy.
func instructionBudget() Rule {
	// 31 when the budget began (2026-06), with about 30% headroom. Raise it
	// only on purpose, in a change of its own.
	const budget = 40
	files := []string{"ROOT_AGENTS.md", "ROOT_CLAUDE.md"}
	const id = "instruction-budget"
	return Rule{
		ID:     id,
		Why:    "the always-loaded agent instructions stay within 40 list items, so they cannot grow unnoticed",
		Inputs: []Input{{Path: files[0], Format: Text}, {Path: files[1], Format: Text}},
		check: func(in Inputs) []Finding {
			total := 0
			counts := make([]string, 0, len(files))
			for _, file := range files {
				text, _ := in[file].(string)
				n := instructionCount(text)
				total += n
				counts = append(counts, fmt.Sprintf("%s %d", file, n))
			}
			r := &report{rule: id, path: files[0]}
			if total > budget {
				r.add("the always-loaded instructions have %d list items (%s), over the budget of %d", total, strings.Join(counts, ", "), budget)
			}
			return r.out
		},
	}
}

// instructionCount counts Markdown list items outside fenced code and HTML
// comments.
func instructionCount(text string) int {
	listItem := regexp.MustCompile(`^\s*(?:[-*]|\d+\.)\s+`)
	inlineComment := regexp.MustCompile(`<!--.*?-->`)
	count := 0
	inFence, inComment := false, false
	for line := range strings.SplitSeq(text, "\n") {
		if inComment {
			inComment = !strings.Contains(line, "-->")
			continue
		}
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		line, _, inComment = strings.Cut(inlineComment.ReplaceAllString(line, ""), "<!--")
		if listItem.MatchString(line) {
			count++
		}
	}
	return count
}
