package pioracle

import (
	"slices"
	"testing"
)

func TestSegmentGridIncludesOneToThreeSegmentsInThreeForms(t *testing.T) {
	paths := segmentGrid()
	n := len(gridSegments)
	if want := 3 * (n + n*n + n*n*n); len(paths) != want {
		t.Fatalf("got %d paths, want %d for one to three segments", len(paths), want)
	}
	for _, want := range []string{"a", "/a/.", "file:///a//%2e"} {
		if !slices.Contains(paths, want) {
			t.Errorf("missing %q", want)
		}
	}
}
