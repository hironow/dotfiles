package latency_test

import (
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/latency"
)

func TestSampleStatus(t *testing.T) {
	for _, tc := range []struct {
		code  int
		valid bool
	}{{-1, false}, {0, true}, {2, true}, {125, true}, {126, false}, {127, false}, {128, true}} {
		if got := latency.SampleStatus(tc.code); got != tc.valid {
			t.Errorf("status %d: got %t, want %t", tc.code, got, tc.valid)
		}
	}
}
