package main

import (
	"os"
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
			if got := violations(name, []byte(tc.data)); !slices.Equal(got, tc.want) {
				t.Errorf("violations(%q, %q) = %q; want %q", name, tc.data, got, tc.want)
			}
		})
	}
}

func TestScanFileSkipsVendorButChecksSiteSourceWithoutRewriting(t *testing.T) {
	tree, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	if err := tree.MkdirAll("site/vendor", 0o700); err != nil {
		t.Fatal(err)
	}
	const dirty = "bad \r\n"
	for _, tc := range []struct {
		path string
		want []string
	}{
		{"site/vendor/app.js", nil},
		{"site/app.js", []string{"site/app.js:1: trailing whitespace"}},
	} {
		t.Run(tc.path, func(t *testing.T) {
			if err := tree.WriteFile(tc.path, []byte(dirty), 0o600); err != nil {
				t.Fatal(err)
			}
			got, err := scanFile(tree, tc.path, true)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, tc.want) {
				t.Errorf("diagnostics = %q; want %q", got, tc.want)
			}
			after, err := tree.ReadFile(tc.path)
			if err != nil {
				t.Fatal(err)
			}
			if string(after) != dirty {
				t.Errorf("scan changed file bytes to %q; want %q", after, dirty)
			}
		})
	}
}

func TestScanFileMissingPath(t *testing.T) {
	tree, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer tree.Close()
	if got, err := scanFile(tree, "removed.txt", false); err != nil || len(got) != 0 {
		t.Errorf("removed tracked file: diagnostics %q, error %v; want silent skip", got, err)
	}
	if _, err := scanFile(tree, "removed.txt", true); err == nil {
		t.Error("explicit missing file: want an error")
	}
}
