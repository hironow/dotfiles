package main

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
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

func TestTheDirectoriesAreReadFromEitherFormOfTheFlag(t *testing.T) {
	t.Parallel()
	opts, err := parseArgs([]string{"--source", "tools/doctor", "--root=/home/x/dotfiles"})
	if err != nil {
		t.Fatalf("parseArgs() = %v", err)
	}
	if opts.source != "tools/doctor" || opts.root != "/home/x/dotfiles" {
		t.Errorf("options = %+v, want both directories", opts)
	}
	if _, err := parseArgs([]string{"--source"}); err == nil {
		t.Error("a flag without its directory was accepted")
	}
	if opts, err := parseArgs(nil); err != nil || opts.root != "." {
		t.Errorf("parseArgs(nil) = %+v, %v; want this directory as the root", opts, err)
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

func TestAnOldBuildWarnsOnceAndTheRunGoesOn(t *testing.T) {
	t.Parallel()
	if findings := buildFreshness(""); len(findings) != 0 {
		t.Errorf("without --source = %+v, want no line: nothing was claimed", findings)
	}
	if findings := buildFreshness("."); len(findings) != 0 {
		t.Errorf("a build that matches = %+v, want no line", findings)
	}
	findings := buildFreshness(t.TempDir())
	if len(findings) != 1 || findings[0].Line.Level != report.Warn || findings[0].Line.Name != "doctor-build" {
		t.Fatalf("an old build = %+v, want one WARN doctor-build", findings)
	}
}

func TestEveryRunEndsWithTheSummaryItsLinesAddUpTo(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	code := printReport([]machine.Finding{
		{Line: report.Line{Level: report.OK, Name: "git", Detail: "git version 2.56.0"}},
		{
			Line:  report.Line{Level: report.Warn, Name: "PATH", Detail: "duplicate command names found"},
			Notes: []string{"    /usr/bin/foo", "    /opt/bin/foo"},
		},
	}, &out)
	if code != 0 {
		t.Errorf("exit = %d, want 0: a warning is not a failure", code)
	}
	printed := out.String()
	for _, want := range []string{
		"OK   git - git version 2.56.0",
		"WARN PATH - duplicate command names found",
		"    /usr/bin/foo",
		"Doctor summary: ok=1 warn=1 err=0 info=0",
	} {
		if !strings.Contains(printed, want) {
			t.Errorf("output = %q, want it to contain %q", printed, want)
		}
	}
	if !strings.HasSuffix(strings.TrimSpace(printed), "info=0") {
		t.Error("the summary is not the last line")
	}
}

func TestAnErrorFailsTheRun(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	code := printReport([]machine.Finding{
		{Line: report.Line{Level: report.Err, Name: "podman", Detail: "missing; run just podman-install"}},
	}, &out)
	if code != 1 {
		t.Errorf("exit = %d, want 1", code)
	}
}
