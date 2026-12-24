package shardcheck

import (
	"maps"
	"slices"
	"strings"
	"testing"
)

// The tokens are built here, so that this file holds none.
func TestPublishableDurationsDropsEveryCredentialShape(t *testing.T) {
	const plain = "tests/unit/test_a.py::test_one"
	durations := map[string]float64{plain: 1}
	for _, prefix := range []string{"sk-", "ghp_", "github_pat_", "xoxb-", "glpat-", "AKIA", "AIza", "tskey-auth-", "-----BEGIN "} {
		durations["tests/unit/test_s.py::test_shape["+prefix+strings.Repeat("a", 20)+"]"] = 1
	}
	kept := slices.Sorted(maps.Keys(PublishableDurations(durations)))
	if want := []string{plain}; !slices.Equal(kept, want) {
		t.Errorf("kept %q, want %q", kept, want)
	}
}
