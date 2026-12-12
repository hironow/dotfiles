// Package latency defines the hook cases and summarizes their wall times.
package latency

import (
	"slices"
	"time"
)

// Percentile returns the nearest-rank percentile of nonempty samples.
// It leaves the caller's samples in their original order.
func Percentile(samples []time.Duration, percent int) time.Duration {
	ordered := slices.Clone(samples)
	slices.Sort(ordered)
	return ordered[(len(ordered)*percent+99)/100-1]
}

// WithinBudget includes a binary p95 exactly at the allowed increase.
func WithinBudget(old, binary, budget time.Duration) bool {
	return binary-old <= budget
}

// Row holds the timed samples for one case, without its warm-ups.
type Row struct {
	Name        string
	Old, Binary []time.Duration
}
