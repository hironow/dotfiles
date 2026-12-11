package rules

import (
	"strings"
	"testing"
)

func TestCoreValueAPIsRequireBothProjections(t *testing.T) {
	r := CoreValueAPIs()
	in := Inputs{}
	for _, p := range r.Inputs {
		in[p.Path] = []CoreUnit{{File: p.Path + "/ok.go"}}
	}
	if got := r.Check(in); len(got) != 0 {
		t.Fatal(got)
	}
	for _, p := range r.Inputs {
		prev := in[p.Path]
		for _, missing := range []any{nil, []CoreUnit{}} {
			in[p.Path] = missing
			got := r.Check(in)
			if len(got) != 1 || got[0].Path != p.Path || got[0].Rule != r.ID {
				t.Fatalf("missing %s: %v", p.Path, got)
			}
		}
		in[p.Path] = prev
	}
}

func TestCoreValueCalls(t *testing.T) {
	for _, tc := range []struct {
		pkg, member     string
		direct, allowed bool
	}{
		{"go/version", "Compare", true, true}, {"go/version", "IsValid", true, true}, {"html", "UnescapeString", true, true}, {"html", "UnescapeString", false, false}, {"go/version", "IsValid", false, false}, {"go/version", "Lang", true, false}, {"html", "Compare", true, false}, {"go/version", "UnescapeString", true, false},
	} {
		u := CoreUnit{Imports: []GoImport{{Path: tc.pkg, Alias: "q"}}, Selectors: []GoSelector{{Qualifier: "unrelated", Name: "EscapeString", Direct: false}, {Qualifier: "q", Name: tc.member, Direct: tc.direct}}}
		got := coreImportProblems(u)
		if tc.allowed {
			if len(got) != 0 {
				t.Fatalf("%+v: %v", tc, got)
			}
		} else if len(got) != 1 || !strings.Contains(got[0], tc.pkg+"."+tc.member) {
			t.Fatalf("%+v: %v", tc, got)
		}
	}
}
