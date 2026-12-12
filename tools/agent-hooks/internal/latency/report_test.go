package latency_test

import (
	"slices"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/latency"
)

func TestPercentileUsesNearestRankWithoutChangingSamples(t *testing.T) {
	for _, test := range []struct {
		name    string
		samples []time.Duration
		p50     time.Duration
		p95     time.Duration
	}{
		{"one", []time.Duration{7}, 7, 7},
		{"odd", []time.Duration{9, 1, 5, 3, 7}, 5, 9},
		{"even", []time.Duration{20, 1, 19, 2, 18, 3, 17, 4, 16, 5, 15, 6, 14, 7, 13, 8, 12, 9, 11, 10}, 10, 19},
	} {
		t.Run(test.name, func(t *testing.T) {
			before := slices.Clone(test.samples)
			if got := latency.Percentile(test.samples, 50); got != test.p50 {
				t.Errorf("p50 = %v, want %v", got, test.p50)
			}
			if got := latency.Percentile(test.samples, 95); got != test.p95 {
				t.Errorf("p95 = %v, want %v", got, test.p95)
			}
			if !slices.Equal(test.samples, before) {
				t.Error("calculating percentiles changed the samples")
			}
		})
	}
}

func TestBudgetIncludesItsBoundary(t *testing.T) {
	old := 10 * time.Millisecond
	budget := 15 * time.Millisecond
	if !latency.WithinBudget(old, old+budget, budget) {
		t.Error("exactly at the budget must pass")
	}
	if latency.WithinBudget(old, old+budget+time.Nanosecond, budget) {
		t.Error("one nanosecond over the budget must fail")
	}
}
