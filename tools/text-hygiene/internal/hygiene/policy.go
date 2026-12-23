// Package hygiene defines the text rules for repository-owned files.
package hygiene

import (
	"bytes"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Excluded uses Git-style slash-separated paths. changelogs.md is intentionally a prefix.
func Excluded(path string) bool {
	for _, prefix := range [...]string{"emulator/", "gcloud/", "protocols/", "skills/", "/private/", "output/", "node_modules/", ".venv/", "tools/rttm/.venv/", "docs/changelogs.md", "glossary/docs/generated/", "site/vendor/"} {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}
func SkipMissing(explicit, missing bool) bool { return !explicit && missing }

// SkipEntry never follows a symlink, even when explicitly named. Only an
// explicitly requested, non-link, non-regular leaf is an error.
func SkipEntry(name string, explicit, leaf, symlink, regular bool) (bool, error) {
	if symlink {
		return true, nil
	}
	if leaf && !regular {
		if explicit {
			return true, fmt.Errorf("not a regular file: %q", name)
		}
		return true, nil
	}
	return false, nil
}

func Violations(name string, data []byte) []string {
	if len(data) == 0 || bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return nil
	}
	var result []string
	text := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
	for i, line := range bytes.Split(text, []byte("\n")) {
		if len(line) > 0 && (line[len(line)-1] == ' ' || line[len(line)-1] == '\t') {
			result = append(result, fmt.Sprintf("%s:%d: trailing whitespace", name, i+1))
		}
	}
	if !bytes.HasSuffix(text, []byte("\n")) {
		result = append(result, name+": missing final newline")
	} else if bytes.Equal(text, []byte("\n")) || bytes.HasSuffix(text, []byte("\n\n")) {
		result = append(result, name+": blank line(s) at end of file")
	}
	return result
}
