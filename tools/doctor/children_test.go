package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// argsOf returns what the one call to a tool passed it.
func argsOf(t *testing.T, commands *fake.Commands, tool string) []string {
	t.Helper()
	var found [][]string
	for _, call := range commands.Calls() {
		if strings.Contains(call.Name, tool) {
			found = append(found, call.Args)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s was called %d time(s), want one: %v", tool, len(found), found)
	}
	return found[0]
}

func TestABuiltCheckerRunsFromTheCheckoutWithItsOwnSource(t *testing.T) {
	t.Parallel()
	for system, suffix := range map[machine.OS]string{machine.Linux: "", machine.Windows: ".exe"} {
		r := newRig(nil)
		r.root, r.host.OS = "/checkout", system
		r.env = func(name string) string { return map[string]string{"CA_DOCTOR_OFFLINE": "1"}[name] }
		r.commands.Install(filepath.FromSlash("/checkout/output/ca-doctor/ca-doctor"+suffix), fake.Reply{Stdout: "OK   ca-roots - fine"})
		wants(t, linesOf(r.doctor), "ca-roots", report.OK, "fine")
		want := []string{"--source", "/checkout/tools/ca-doctor", "--summary", "--offline"}
		if got := argsOf(t, r.commands, "ca-doctor"); !slices.Equal(got, want) {
			t.Errorf("arguments = %q, want %q", got, want)
		}
	}
}

func TestAnOllamaViolationIsReportedOnceAndNotAsACheckThatDidNotRun(t *testing.T) {
	t.Parallel()
	r := newRig(nil)
	r.commands.Install("uv", fake.Reply{Stdout: "ERR  ollama-owner - two owners\n", ExitCode: 1})
	byName := linesOf(r.doctor)
	if extra := byName["ollama-inspection"]; len(extra) != 0 {
		t.Errorf("ollama-inspection = %v, want no line: the check ran and found the violation", extra)
	}
	// The other checkers always exit 0, so their exit 1 stays a crash.
	for _, name := range []string{"ai-tools", "agent-hook"} {
		wants(t, byName, name, report.Warn, "exit 1")
	}
}
