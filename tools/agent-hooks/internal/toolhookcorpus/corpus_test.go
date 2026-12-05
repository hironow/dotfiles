package toolhookcorpus_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/toolhookcorpus"
)

func TestFormatterLoadsNumberedScenarios(t *testing.T) {
	scenarios := toolhookcorpus.Formatter(t)
	if len(scenarios) == 0 {
		t.Fatal("empty formatter corpus")
	}
	for i, scenario := range scenarios {
		if scenario.Line != i+1 {
			t.Fatalf("scenario %d has line %d, want %d", i, scenario.Line, i+1)
		}
	}
}

type checkRecorder struct {
	testing.TB
	reported bool
}

func (r *checkRecorder) Errorf(string, ...any) { r.reported = true }

func TestExpectedCheckReportsMismatches(t *testing.T) {
	plain := toolhookcorpus.Expected{Exit: 7, Stdout: "@ROOT@", Stderr: "note"}
	forwarded := toolhookcorpus.Expected{Stdout: `{"n":1}`, StdoutJSON: true}
	sub := strings.NewReplacer(toolhookcorpus.Root, "fixture").Replace
	for _, tc := range []struct {
		name           string
		want           toolhookcorpus.Expected
		exit           int
		stdout, stderr string
		reported       bool
	}{
		{"plain match", plain, 7, "fixture", "note", false},
		{"different exit", plain, 0, "fixture", "note", true},
		{"different stderr", plain, 7, "fixture", "", true},
		{"different literal stdout", plain, 7, "fixture\n", "note", true},
		{"equal JSON value", forwarded, 0, "{\"n\": 1.0}\n", "", false},
		{"different JSON value", forwarded, 0, "{\"n\":2}\n", "", true},
		{"two lines", forwarded, 0, "{\"n\":1}\n\n", "", true},
		{"newline not at end", forwarded, 0, "\n{\"n\":1}", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := &checkRecorder{TB: t}
			tc.want.Check(recorder, tc.name, tc.exit, tc.stdout, tc.stderr, sub)
			if recorder.reported != tc.reported {
				t.Errorf("Check reported a mismatch = %t, want %t", recorder.reported, tc.reported)
			}
		})
	}
}
