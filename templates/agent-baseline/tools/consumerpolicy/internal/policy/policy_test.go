package policy

import (
	"strings"
	"testing"
)

func TestLockDecisions(t *testing.T) {
	lit := Package{Name: "LiteLLM", Version: "1.106.2"}
	old := Lock{Format: 1, Packages: []Package{lit}}
	for _, tc := range []struct {
		version string
		bad     bool
	}{{"1.106.1", false}, {"1.106.2", false}, {"1.106.3", true}, {"1.106.2rc1", true}} {
		l := old
		l.Packages = []Package{{Name: "LiteLLM", Version: tc.version}}
		plan, err := PlanLock(l, true)
		if (err != nil) != tc.bad || plan.NeedsBase() {
			t.Fatalf("unchanged %s: %v", tc.version, err)
		}
	}
	next := Lock{Packages: []Package{{Name: "new", Edges: []Dependency{{Name: "adapter", Kind: "dev"}}}, {Name: "adapter", Edges: []Dependency{{Name: "litellm", Kind: "runtime"}}}, lit}}
	plan, err := PlanLock(next, false)
	if err != nil || !plan.NeedsBase() || plan.Compare(old) == nil || plan.Compare(next) != nil {
		t.Fatalf("transitive expansion: %v", err)
	}
}

func TestLayout(t *testing.T) {
	const root = "100644 deadbeef 0\tjustfile\x00"
	for _, tc := range []struct {
		entries string
		bad     bool
	}{
		{"100644 aa 0\tpipeline.yml", true},
		{"100644 aa 0\tcompose.yaml", false},
		{"100644 aa 0\tnested/compose.yaml", true},
		{"100644 aa 0\tdocker-compose.yaml", true},
		{"", false},
		{"100644 aa 0\tglossary/mod.just", false},
		{"100644 aa 0\tnested/justfile", true},
		{"160000 aa 0\tnested/justfile", false},
		{"100644 aa 1\tunmerged", true},
		{"100644 aa 0\tdocker/a.Dockerfile", true},
		{"100644 aa 0\tdocker/a.Dockerfile\x00100644 bb 0\tdocker/b.Dockerfile", false},
	} {
		if err := CheckLayout(root + tc.entries); (err != nil) != tc.bad {
			t.Errorf("%q: %v", tc.entries, err)
		}
	}
}

func TestLayoutShapes(t *testing.T) {
	for _, tc := range []struct {
		entries string
		bad     bool
		want    string
	}{
		{"100644 blob 0\x00", true, "invalid or unmerged index entry"},
		{"100755 deadbeef 0\tjustfile\x00", false, ""},
		{"100644 deadbeef 0\tjustfile\x00100644 aa 0\tDockerfile\x00", false, ""},
	} {
		err := CheckLayout(tc.entries)
		if (err != nil) != tc.bad || (tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want))) {
			t.Errorf("%q: %v", tc.entries, err)
		}
	}
}
