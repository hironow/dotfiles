package rules

import (
	"slices"
	"testing"
)

func TestPySplitlinesFinalCarriageReturn(t *testing.T) {
	if got := pySplitlines("one\r"); !slices.Equal(got, []string{"one"}) {
		t.Errorf("final CR: got %q, want one line containing one", got)
	}
}

func TestPyStripFileSeparators(t *testing.T) {
	if got, want := pyStrip("\x1ca\x1cb\x1c"), "a\x1cb"; got != want {
		t.Errorf("pyStrip: got %q, want %q", got, want)
	}
}

func TestPyLowerSigmaContext(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"ΟΣ", "ος"},
		{"Ο\u0301Σ!", "ο\u0301ς!"},
		{"ΟΣ'Α", "οσ'α"},
		{"\u0301Σ", "\u0301σ"},
	} {
		if got := pyLower(c.in); got != c.want {
			t.Errorf("pyLower(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestPyInvalidCodepointRangeEdges(t *testing.T) {
	for _, c := range []struct {
		points []int
		want   bool
	}{
		{[]int{0x1, 0x8, 0xE, 0x1F, 0x7F, 0x9F, 0xFDD0, 0xFDEF, 0x10FFFF}, true},
		{[]int{0x9, 0x20, 0x7E, 0xA0, 0xFDCF, 0xFDF0, 0x10FFFD}, false},
	} {
		for _, n := range c.points {
			if got := pyInvalidCodepoint(n); got != c.want {
				t.Errorf("pyInvalidCodepoint(%U) = %t, want %t", n, got, c.want)
			}
		}
	}
}
