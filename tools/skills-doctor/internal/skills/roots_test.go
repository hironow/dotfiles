package skills

import (
	"slices"
	"testing"
)

func TestProjects(t *testing.T) {
	got, err := Projects([]byte(`{"projects":{"/h/b":{},"/h/a":{"x":1}},"other":1}`))
	if want := []string{"/h/a", "/h/b"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %v, %v, want %v", got, err, want)
	}
	if got, err := Projects([]byte(`{}`)); err != nil || len(got) != 0 {
		t.Errorf("no projects: got %v, %v", got, err)
	}
	if _, err := Projects([]byte(`not json`)); err == nil {
		t.Error("a file that is not JSON records nothing, and nobody is told")
	}
}

func TestTooWide(t *testing.T) {
	for path, want := range map[string]bool{
		"/":                true,
		"/home":            true,
		"/home/me":         true,
		"/home/me/":        true,
		"/home/me/x/..":    true,
		"//server/share/p": true,
		`\\server\share\p`: true,
		"/home/me/project": false,
		"/home/me-too":     false,
		"/srv/project":     false,
	} {
		if got := TooWide(path, "/home/me"); got != want {
			t.Errorf("TooWide(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestOutermost(t *testing.T) {
	got := Outermost([]string{"/h/p/sub", "/h/p", "/h/p2", "/h/p", "/h/p/node_modules/kit"})
	if want := []string{"/h/p", "/h/p/node_modules/kit", "/h/p2"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
