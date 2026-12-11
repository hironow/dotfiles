package main

import "testing"

func TestParseJUnitReadsEveryOutcome(t *testing.T) {
	data := `<?xml version="1.0" encoding="utf-8"?><testsuites><testsuite name="pytest">
<testcase classname="tests.unit.test_a" name="test_one" time="0.5"/>
<testcase classname="tests.unit.test_a" name="test_two" time="1.25"><skipped type="pytest.skip" message="x"/></testcase>
<testcase classname="tests.unit.test_b.TestThing" name="test_method" time="2"><failure message="boom"/></testcase>
<testcase classname="tests.unit.test_b" name="test_param[npm:@openai/codex-latest]" time="0.1"><skipped/><error message="e"/></testcase>
</testsuite></testsuites>`
	got, err := parseJUnit([]byte(data))
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 4 {
		t.Fatalf("got %d cases, want 4: %+v", len(got), got)
	}
	wantOutcome := []string{"passed", "skipped", "failed", "error"}
	for i, c := range got {
		if c.Outcome != wantOutcome[i] {
			t.Errorf("case %d outcome = %q, want %q", i, c.Outcome, wantOutcome[i])
		}
	}
	if got[1].Seconds != 1.25 {
		t.Errorf("seconds = %v, want 1.25", got[1].Seconds)
	}
}
