package main

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/latency"
)

func TestTableReportsMillisecondsAndMachine(t *testing.T) {
	rows := []latency.Row{{
		Name:   "claude/pre/command-guard/pass",
		Binary: []time.Duration{2 * time.Millisecond, 3 * time.Millisecond, 4 * time.Millisecond},
	}}
	got := table(rows, 15*time.Millisecond, "darwin", "arm64", "go1.27.3", 3)
	lines := strings.Split(strings.TrimSpace(got), "\n")
	if want := []string{"case", "runs", "binary-p50", "binary-p95", "ok"}; !slices.Equal(strings.Fields(lines[0]), want) {
		t.Fatalf("columns = %q, want %q", lines[0], want)
	}
	if want := []string{rows[0].Name, "3", "3.0", "4.0", "true"}; !slices.Equal(strings.Fields(lines[1]), want) {
		t.Errorf("row = %q, want %q", lines[1], want)
	}
	if lines[2] != "darwin/arm64 go1.27.3 N=3" {
		t.Errorf("machine line = %q", lines[2])
	}
}
