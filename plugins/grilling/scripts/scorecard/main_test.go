package main

import (
	"strings"
	"testing"
)

func TestScorecard(t *testing.T) {
	out, err := scorecard([]string{"5", "3", "2", "4"})
	if err != nil {
		t.Fatal(err)
	}
	chart, legend, ok := strings.Cut(out, "```\nLegend / 凡例:\n")
	if !ok || !strings.HasPrefix(chart, "```text\n") {
		t.Fatalf("missing chart/legend boundary: %q", out)
	}
	for _, r := range chart {
		if r > 127 {
			t.Fatalf("non-ASCII chart: %c", r)
		}
	}
	for _, want := range []string{"G Guts        [#####] 5", "R Resilience  [###--] 3", "I Initiative  [##---] 2", "T Tenacity    [####-] 4", "Total GRIT: 14 / 20"} {
		if !strings.Contains(chart, want) {
			t.Errorf("missing %q", want)
		}
	}
	if legend != "\n- Guts: 度胸・闘志\n- Resilience: 復元力・粘り強さ\n- Initiative: 自発性・主体性\n- Tenacity: 執念・やり切る力\n" {
		t.Errorf("wrong legend: %q", legend)
	}
}

func TestInvalidScoresProduceNoReport(t *testing.T) {
	for _, a := range [][]string{nil, {"1", "2", "3"}, {"1", "1", "1", "1", "1"}, {"0", "1", "1", "1"}, {"1", "6", "1", "1"}, {"1", "1", "１", "1"}, {"1", "1", "1", "+3"}} {
		if out, err := scorecard(a); err == nil || out != "" {
			t.Errorf("%q: got %q, %v", a, out, err)
		}
	}
}
