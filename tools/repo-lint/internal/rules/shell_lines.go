package rules

import "strings"

// shellCommandLines normalizes the simple command lines used by lint rules.
// It is not a shell parser: each caller matches its own restricted grammar.
func shellCommandLines(raw string) []string {
	var lines []string
	pending := ""
	for line := range strings.SplitSeq(strings.ReplaceAll(raw, "\r\n", "\n"), "\n") {
		full := pending + line
		normalized := normalizeShellCommandLine(full)
		// Check the untrimmed source to distinguish a continuation from a
		// backslash followed by whitespace. A comment cannot continue a line.
		if before, more := strings.CutSuffix(full, ` \`); more && strings.HasSuffix(normalized, ` \`) {
			pending = before + " "
			continue
		}
		if normalized != "" {
			lines = append(lines, normalized)
		}
		pending = ""
	}
	if pending != "" {
		lines = append(lines, pending+`\`)
	}
	return lines
}

// Collapse horizontal padding outside quotes; quoted arguments and shell
// operators are retained for a lint rule's grammar, not passed to a shell.
func normalizeShellCommandLine(line string) string {
	var normalized strings.Builder
	var quote byte
	space, escaped := false, false
	for i := 0; i < len(line); i++ {
		c := line[i]
		if quote == 0 && !escaped && (c == ' ' || c == '\t') {
			space = normalized.Len() > 0
			continue
		}
		if c == '#' && quote == 0 && !escaped && (space || normalized.Len() == 0) {
			break
		}
		if space {
			normalized.WriteByte(' ')
			space = false
		}
		normalized.WriteByte(c)
		switch {
		case escaped:
			escaped = false
		case c == '\\' && quote != '\'':
			escaped = true
		case c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		}
	}
	return normalized.String()
}
