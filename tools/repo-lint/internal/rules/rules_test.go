package rules

import (
	"slices"
	"testing"
)

func TestCheckAllKeepsRuleAndFindingOrder(t *testing.T) {
	first := Rule{ID: "one", check: func(Inputs) []Finding {
		return []Finding{{Path: "a", Rule: "one", Message: "m1"}, {Path: "a", Rule: "one", Message: "m2"}}
	}}
	second := Rule{ID: "two", check: func(Inputs) []Finding {
		return []Finding{{Path: "b", Rule: "two", Message: "n1"}}
	}}
	got := CheckAll([]Rule{first, second}, Inputs{})
	want := []Finding{
		{Path: "a", Rule: "one", Message: "m1"},
		{Path: "a", Rule: "one", Message: "m2"},
		{Path: "b", Rule: "two", Message: "n1"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestPathsDeduplicatesAndSorts(t *testing.T) {
	inputs := []Rule{
		{Inputs: []Input{{Path: "b", Format: Text}, {Path: "a", Format: Text}}},
		{Inputs: []Input{{Path: "b", Format: YAML}, {Path: "c", Format: Text}}},
	}
	got := Paths(inputs)
	if len(got) != 3 {
		t.Fatalf("want a, b, c once each: %v", got)
	}
	for i, want := range []string{"a", "b", "c"} {
		if got[i].Path != want {
			t.Fatalf("path %d = %q, want %q", i, got[i].Path, want)
		}
	}
}
