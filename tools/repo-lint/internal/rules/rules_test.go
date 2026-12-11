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
