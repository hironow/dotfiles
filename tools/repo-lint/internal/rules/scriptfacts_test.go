package rules

import "testing"

// The helpers read their patterns as the removed Python tests' re.search
// did. Expected answers are CPython 3.14.5 results on the same text.
func TestFactHelpersReadPatternsLikePython(t *testing.T) {
	const f = "f"
	for _, c := range []struct {
		name     string
		check    factCheck
		text     string
		problems int
	}{
		// é is a word character, so there is no \b before fstrim.
		{"matches: no boundary after é", matches(f, `\bfstrim\b`), "éfstrim /", 1},
		{"matches: NBSP is \\s", matches(f, `pgrep\s+-x`), "pgrep\u00a0-x", 0},
		{"noMatch: no boundary after é", noMatch(f, `\bnpm\b`), "énpm", 0},
		{"noLine: NBSP is \\s", noLine(f, `^\s*[^#]*&\s+podman\b`), "x\n&\u00a0podman ps", 1},
	} {
		if got := c.check(map[string]string{f: c.text}); len(got) != c.problems {
			t.Errorf("%s: %q gives %q, want %d problems", c.name, c.text, got, c.problems)
		}
	}
}

// accepts: the rule finds nothing after the change.
func accepts(t *testing.T, r Rule, base func() Inputs, change func(Inputs)) {
	t.Helper()
	in := base()
	change(in)
	if got := findingsOf(t, r, in); len(got) != 0 {
		t.Errorf("%s rejects an input Python accepted: %v", r.ID, got)
	}
}
