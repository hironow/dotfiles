package main

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/diagnosis"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// linesOf are the lines of a whole report about a machine, by name.
func linesOf(d *doctor) map[string][]report.Line {
	byName := map[string][]report.Line{}
	for _, finding := range diagnosis.Findings(d.facts()) {
		byName[finding.Line.Name] = append(byName[finding.Line.Name], finding.Line)
	}
	return byName
}

// wants fails unless the only line of a name has this level and text in it.
func wants(t *testing.T, byName map[string][]report.Line, name string, level report.Level, text string) {
	t.Helper()
	lines := byName[name]
	if len(lines) != 1 || lines[0].Level != level || !strings.Contains(lines[0].Detail, text) {
		t.Errorf("%s = %v, want one %s with %q", name, lines, level, text)
	}
}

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

func TestTheHelpNamesEveryCommand(t *testing.T) {
	t.Parallel()
	var out strings.Builder
	if code := run([]string{"--help"}, &out); code != 0 {
		t.Errorf("exit = %d, want 0", code)
	}
	for _, name := range []string{"--source", "--root", "--only", "ai-tools", "git-bash --to-set", "npm-rogue --prune", "python-retired --prune"} {
		if !strings.Contains(out.String(), name) {
			t.Errorf("the help does not name %s", name)
		}
	}
}

func TestTheBuildKnowsWhetherItMatchesTheCheckoutItIsGiven(t *testing.T) {
	t.Parallel()
	if !SourceMatches(".") {
		t.Error("SourceMatches(.) = false for the directory this test was built from")
	}
	if SourceMatches(t.TempDir()) || SourceMatches("") {
		t.Error("SourceMatches = true for a folder without the source")
	}
}

func TestAnEmptyMachineIsReportedAndNothingIsClaimed(t *testing.T) {
	t.Parallel()
	for _, system := range []machine.OS{machine.Linux, machine.Darwin, machine.Windows} {
		r := newRig(nil)
		r.host.OS = system
		byName := linesOf(r.doctor)
		wants(t, byName, "git", report.Err, "missing")
		wants(t, byName, "PATH", report.Warn, "validation error")
		wants(t, byName, "dump-host", report.Warn, "cannot resolve")
		wants(t, byName, "ca-build", report.Warn, "just ca-doctor-build")
		if calls := r.commands.Calls(); len(calls) != 0 {
			t.Errorf("calls = %v, want none: nothing is installed", calls)
		}
	}
}
