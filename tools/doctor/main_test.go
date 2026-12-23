package main

import (
	"strings"
	"testing"
)

func TestAnUnknownFlagIsRejectedBeforeAnythingIsChecked(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	code := run([]string{"--summary"}, &out)
	if code != 2 {
		t.Fatalf("exit = %d, want 2 for a flag this build does not know", code)
	}
	first := strings.SplitN(out.String(), "\n", 2)[0]
	if !strings.HasPrefix(first, "ERR  doctor-arguments - ") {
		t.Errorf("first line = %q, want one ERR doctor-arguments line", first)
	}
	if strings.Count(strings.TrimSpace(out.String()), "\n") != 0 {
		t.Errorf("output = %q, want exactly one line so a caller can tell a stale build from a finding", out.String())
	}
}

func TestEveryRunEndsWithASummaryAndTellsTheTruthAboutItsExitCode(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	code := run(nil, &out)
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "Doctor summary: ") {
		t.Fatalf("last line = %q, want the summary", last)
	}
	wantCode := 0
	if !strings.Contains(last, "err=0") {
		wantCode = 1
	}
	if code != wantCode {
		t.Errorf("exit = %d, want %d for %q", code, wantCode, last)
	}
}

func TestTheBuildKnowsWhetherItMatchesTheCheckoutItIsGiven(t *testing.T) {
	t.Parallel()
	if !SourceMatches(".") {
		t.Error("SourceMatches(.) = false for the directory this test was built from")
	}
	if SourceMatches(t.TempDir()) {
		t.Error("SourceMatches(empty dir) = true")
	}
}

func TestASourceThatDoesNotMatchIsOneWarningAndTheRunGoesOn(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	code := run([]string{"--source", t.TempDir()}, &out)
	if !strings.Contains(out.String(), "WARN doctor-build - ") {
		t.Errorf("output = %q, want a WARN doctor-build line", out.String())
	}
	if !strings.Contains(out.String(), "Doctor summary: ") {
		t.Error("a stale build stopped the run instead of warning and going on")
	}
	if code != 0 {
		t.Errorf("exit = %d, want 0: an old build is a warning, not an error", code)
	}
}
