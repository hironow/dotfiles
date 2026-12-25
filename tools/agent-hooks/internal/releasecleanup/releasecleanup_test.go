package releasecleanup_test

import (
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/releasecleanup"
)

func TestAReleaseIsKeptByAnyMention(t *testing.T) {
	const id = "0123456789abcdef"
	for name, c := range map[string]struct {
		texts []string
		kept  bool
	}{
		"nothing names it":                       {nil, false},
		"another one is named":                   {[]string{"/d/releases/fedcba9876543210/agent-hook"}, false},
		"a link":                                 {[]string{"/d/releases/" + id + "/agent-hook"}, true},
		"a link on Windows":                      {[]string{`C:\d\releases\` + id + `\agent-hook.exe`}, true},
		"a registration":                         {[]string{`{}`, `{"hooks":{"Pre":[{"hooks":[{"command":"$HOME/x/` + id + `/agent-hook"}]}]}}`}, true},
		"an escaped registration":                {[]string{`{"command":"012345678\u0039abcde\u0066"}`}, true},
		"escaped, in a file with a member twice": {[]string{`{"a":1,"a":"0123456789\u0061bcdef"}`}, true},
		"a file that is no JSON":                 {[]string{`{"command": ` + id}, true},
		"escaped, in a file that is no JSON":     {[]string{`{"command":"0123456789\u0061bcdef"`}, false},
		"in capitals":                            {[]string{"0123456789ABCDEF"}, false},
		"cut short":                              {[]string{"0123456789abcde"}, false},
	} {
		want := []string{id}
		if c.kept {
			want = []string{}
		}
		names := []string{id}
		if got := releasecleanup.Unreferenced(names, c.texts); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
		if names[0] != id {
			t.Errorf("%s: the names it was given changed", name)
		}
	}
}

func TestOnlyAReleaseIsEverUnreferenced(t *testing.T) {
	names := []string{".build.lock", "0123456789abcde", "0123456789ABCDEF", "0123456789abcdef0", ".tmp-agent-hook-1", "fedcba9876543210"}
	if got := releasecleanup.Unreferenced(names, nil); !slices.Equal(got, []string{"fedcba9876543210"}) {
		t.Errorf("%v", got)
	}
}

func TestAReleaseGoesOnlyWhenItIsStillUnreferenced(t *testing.T) {
	const id = "0123456789abcdef"
	for _, c := range []struct {
		texts  []string
		remove bool
		goes   bool
		line   string
	}{
		{nil, false, false, ""},
		{nil, true, true, "agent-hook gc: deleted " + id},
		{[]string{"/r/" + id + "/agent-hook"}, true, false, "agent-hook gc: kept " + id + "; a reference changed"},
		{[]string{"/r/" + id + "/agent-hook"}, false, false, ""},
	} {
		if goes, line := releasecleanup.Goes(id, c.texts, c.remove); goes != c.goes || line != c.line {
			t.Errorf("%v, remove %v: %v, %q", c.texts, c.remove, goes, line)
		}
	}
}
