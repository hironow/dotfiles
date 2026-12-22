package skills

import (
	"slices"
	"testing"
)

func TestBlobIDs(t *testing.T) {
	// `printf 'hello\n' | git hash-object --stdin`
	const hello = "ce013625030ba8dba906f756967f9e9ca394464a"
	if got := BlobIDs([]byte("hello\n")); !slices.Equal(got, []string{hello}) {
		t.Errorf("got %v", got)
	}
	// A checkout with core.autocrlf has CRLF where the repository has LF.
	if got := BlobIDs([]byte("hello\r\n")); len(got) != 2 || got[1] != hello {
		t.Errorf("CRLF: got %v", got)
	}
}

func TestUnpublished(t *testing.T) {
	files := map[string][]string{
		"SKILL.md":                    {"1"},
		"scripts/a.py":                {"x", "2"},
		"scripts/changed.py":          {"9"},
		"scripts/__pycache__/a.pyc":   {"9"},
		".remember/now.md":            {"9"},
		"docs/not.remember/really.md": {"9"},
	}
	got := Unpublished(files, []map[string]bool{{"1": true}, {"2": true}})
	if want := []string{"docs/not.remember/really.md", "scripts/changed.py"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
