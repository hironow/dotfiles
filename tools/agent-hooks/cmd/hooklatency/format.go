package main

import (
	"fmt"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/latency"
)

// Table renders milliseconds and the machine on which they were measured.
func table(rows []latency.Row, budget time.Duration, goos, goarch, version string, runs int) string {
	var text strings.Builder
	columns := tabwriter.NewWriter(&text, 0, 4, 2, ' ', 0)
	fmt.Fprintln(columns, "case\truns\told-p50\told-p95\tbinary-p50\tbinary-p95\tΔp95\tok")
	for _, row := range rows {
		old95, binary95 := latency.Percentile(row.Old, 95), latency.Percentile(row.Binary, 95)
		fmt.Fprintf(columns, "%s\t%d\t%.1f\t%.1f\t%.1f\t%.1f\t%.1f\t%t\n",
			row.Name, len(row.Old), milliseconds(latency.Percentile(row.Old, 50)), milliseconds(old95),
			milliseconds(latency.Percentile(row.Binary, 50)), milliseconds(binary95), milliseconds(binary95-old95),
			latency.WithinBudget(old95, binary95, budget))
	}
	// The only destination is a strings.Builder, which cannot fail.
	_ = columns.Flush()
	fmt.Fprintf(&text, "%s/%s %s N=%d\n", goos, goarch, version, runs)
	return text.String()
}

func milliseconds(duration time.Duration) float64 {
	return float64(duration) / float64(time.Millisecond)
}
