package main

import "testing"

func TestCompareRequiresComparableMeasurements(t *testing.T) {
	scan := func(n int) baseline {
		return baseline{
			Context: targets{Category: "naming", Files: []string{"a.go"}},
			Scan: snapshot{
				Version: "1",
				Rules:   map[string]string{"naming/rule.yaml": "v1"},
				Counts:  map[string]map[string]int{"naming": {"a.go": n}},
			},
			PrimaryCount: n,
		}
	}

	before := scan(2)
	for count, want := range map[int]string{1: "keep", 2: "assess-simplification", 3: "revert"} {
		got, err := compare(before, scan(count))
		if err != nil || got["decision"] != want {
			t.Errorf("2 to %d: got %v, %v; want %s", count, got, err, want)
		}
	}

	changed := scan(1)
	changed.Scan.Rules["naming/rule.yaml"] = "v2"
	if _, err := compare(before, changed); err == nil {
		t.Error("accepted a lower count under different rules")
	}
	delete(before.Scan.Counts["naming"], "a.go")
	if _, err := compare(before, scan(0)); err == nil {
		t.Error("treated a missing baseline as zero findings")
	}
}
