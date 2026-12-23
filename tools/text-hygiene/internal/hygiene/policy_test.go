package hygiene

import (
	"slices"
	"testing"
)

func TestViolations(t *testing.T) {
	const name = "notes.txt"
	for _, tc := range []struct {
		name, data string
		want       []string
	}{
		{"empty", "", nil},
		{"NUL at first byte", "\x00bad ", nil},
		{"invalid UTF-8 without NUL", "bad\xff ", nil},
		{"clean CRLF with interior blank line", "one\r\n\r\ntwo\r\n", nil},
		{"space before CRLF", "one\r\n日本語 \r\n", []string{"notes.txt:2: trailing whitespace"}},
		{"tab before LF", "one\t\n", []string{"notes.txt:1: trailing whitespace"}},
		{"unterminated text", "one", []string{"notes.txt: missing final newline"}},
		{"only a newline", "\n", []string{"notes.txt: blank line(s) at end of file"}},
		{"extra final newline", "one\n\r\n", []string{"notes.txt: blank line(s) at end of file"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := Violations(name, []byte(tc.data)); !slices.Equal(got, tc.want) {
				t.Errorf("violations(%q, %q) = %q; want %q", name, tc.data, got, tc.want)
			}
		})
	}
}

func TestEntryScope(t *testing.T) {
	for _, tc := range []struct {
		name                                      string
		explicit, leaf, link, regular, skip, fail bool
	}{
		{"explicit link", true, true, true, false, true, false},
		{"discovered link", false, true, true, false, true, false},
		{"ancestor link", true, false, true, false, true, false},
		{"ancestor directory", true, false, false, false, false, false},
		{"explicit directory", true, true, false, false, true, true},
		{"gitlink", false, true, false, false, true, false},
		{"regular", true, true, false, true, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			skip, err := SkipEntry("example", tc.explicit, tc.leaf, tc.link, tc.regular)
			if skip != tc.skip || (err != nil) != tc.fail {
				t.Fatalf("skip=%t, err=%v", skip, err)
			}
		})
	}
}

func TestScanScope(t *testing.T) {
	for _, tc := range []struct {
		path     string
		excluded bool
	}{{"site/vendor/app.js", true}, {"site/source.js", false}, {"docs/changelogs.md.backup", true}, {"/private/f", true}, {"private/f", false}, {"x/site/vendor/a", false}, {"glossary/docs/generated/roles.md", true}, {"glossary/docs/findings.md", false}} {
		if Excluded(tc.path) != tc.excluded {
			t.Errorf("wrong scope for %q", tc.path)
		}
	}
	for _, tc := range []struct{ explicit, missing, alwaysSkip bool }{{true, true, false}, {true, false, false}, {false, true, true}, {false, false, false}} {
		if SkipMissing(tc.explicit, tc.missing) != tc.alwaysSkip {
			t.Error(tc)
		}
	}
}
