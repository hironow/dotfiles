// Package markers checks Conventional Commit breaking-change declarations.
package markers

import (
	"regexp"
	"strings"
)

// ValidMessage reports whether the subject marker and breaking-change trailer agree.
func ValidMessage(message string) bool {
	breakingSubject := regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]*(?:\([^()]+\))?!: \S`)
	trailer := regexp.MustCompile(`^(BREAKING CHANGE|[a-zA-Z0-9-]+)(?::(?:[ \t]|$)| #)`)
	separator := regexp.MustCompile(`\n[ \t]*\n`)
	parts := separator.Split(strings.TrimRight(strings.ReplaceAll(message, "\r\n", "\n"), " \t\n"), -1)
	subject, _, _ := strings.Cut(parts[0], "\n")
	marked := breakingSubject.MatchString(subject)
	hasFooter := false
	// Only trailing paragraphs beginning with a footer token count, not examples in the body.
	for i := len(parts) - 1; i > 0; i-- {
		lines := strings.Split(parts[i], "\n")
		if !trailer.MatchString(lines[0]) {
			break
		}
		for j := 0; j < len(lines); {
			line := lines[j]
			j++
			next := j
			for next < len(lines) && !trailer.MatchString(lines[next]) {
				next++
			}
			if strings.HasPrefix(line, "BREAKING CHANGE:") && trailer.MatchString(line) {
				value := strings.TrimSpace(strings.TrimPrefix(line, "BREAKING CHANGE:") + "\n" + strings.Join(lines[j:next], "\n"))
				if value == "" {
					return false
				}
				hasFooter = true
			}
			j = next
		}
	}
	return marked == hasFooter
}
