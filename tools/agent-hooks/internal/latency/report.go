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

// WithinBudget includes a p95 exactly at the limit.
func WithinBudget(binary, budget time.Duration) bool {
	return binary <= budget
}

// Row holds the timed samples for one case, without its warm-ups.
type Row struct {
	Name   string
	Binary []time.Duration
}
