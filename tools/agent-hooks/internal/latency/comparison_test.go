package latency_test

import (
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/latency"
)

func TestSampleAcceptance(t *testing.T) {
	c := latency.Case{Name: "case", FileName: "x.go", Content: "original", Changes: true, Reset: true}
	if c.WarmFile("original") == nil || c.WarmFile("formatted") != nil {
		t.Fatal("required formatter change not enforced")
	}
	if c.CheckFile("different", "formatted", true) == nil || c.CheckFile("formatted", "formatted", false) != nil {
		t.Fatal("formatted payload mismatch")
	}
	c.Reset = false
	c.Changes = false
	if c.WarmFile("original") != nil || c.CheckFile("different", "formatted", true) != nil {
		t.Fatal("nonformatter case should ignore file content")
	}
	if latency.BinaryOrder(1) != [2]bool{true, false} || latency.BinaryOrder(2) != [2]bool{false, true} {
		t.Fatal("run order must alternate")
	}
	for _, tc := range []struct {
		n  int
		ok bool
	}{{9, false}, {10, false}, {11, true}, {12, false}} {
		if (latency.CheckLogGrowth(10, tc.n) == nil) != tc.ok {
			t.Errorf("10 to %d", tc.n)
		}
	}
}
