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

func TestProductionGoFileExcludesTestsAndNonGo(t *testing.T) {
	for _, name := range []string{"x_test.go", "readme.md", "x.go.txt"} {
		if ProductionGoFile(name) {
			t.Fatalf("%s is not production Go", name)
		}
	}
	if !ProductionGoFile("x.go") {
		t.Fatal("x.go is production Go")
	}
}

func TestRequireProductionCoreUnitsAcceptsProjections(t *testing.T) {
	if err := RequireProductionCoreUnits("pkg", []CoreUnit{{File: "pkg/x.go"}}); err != nil {
		t.Fatal(err)
	}
	if err := RequireProductionCoreUnits("pkg", nil); err == nil || !strings.Contains(err.Error(), "no production Go files") {
		t.Fatalf("empty projection: %v", err)
	}
}

func TestCoreValueAPIRejectsSelfAliases(t *testing.T) {
	u := CoreUnit{Imports: []GoImport{{Path: "html", Alias: "."}}}
	if got := coreImportProblems(u); len(got) != 1 || !strings.Contains(got[0], "requires a named import") {
		t.Fatalf("dot import: %v", got)
	}
}
