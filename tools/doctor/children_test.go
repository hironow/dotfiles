package main

import (
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// childHost builds a doctor whose built checkers and uv answer as told. The
// variables are the environment doctor itself was started with.
func childHost(t *testing.T, variables map[string]string, uv fake.Reply) (*doctor, *fake.Commands) {
	t.Helper()
	commands := fake.NewCommands()
	commands.Install("uv", uv)
	d := &doctor{
		commands: commands,
		root:     "/checkout",
		home:     "/home/x",
		host:     machine.Host{OS: machine.Linux},
		env:      func(name string) string { return variables[name] },
	}
	binaries := map[string]string{}
	for _, child := range builtChildren {
		binary := d.path("output", child.source, child.source)
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		binaries[binary] = ""
		commands.Install(binary, fake.Reply{Stdout: "OK   " + child.name + "-fine"})
	}
	d.files = fake.NewFiles(binaries)
	return d, commands
}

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

func TestTheCaCheckGoesOnTheNetworkUnlessTheOperatorSaysOffline(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		value string
		want  []string
	}{
		{"not set", "", []string{"--summary"}},
		{"1 means offline", "1", []string{"--summary", "--offline"}},
		{"0 means online", "0", []string{"--summary"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d, commands := childHost(t, map[string]string{"CA_DOCTOR_OFFLINE": c.value}, fake.Reply{Stdout: "OK   x"})
			d.children()
			got := argsOf(t, commands, "ca-doctor")
			want := append([]string{"--source", d.path("tools", "ca-doctor")}, c.want...)
			if !slices.Equal(got, want) {
				t.Errorf("ca-doctor arguments = %q, want %q", got, want)
			}
			// The variable is the CA check's own: the others keep theirs.
			if others := argsOf(t, commands, "crypto-doctor"); slices.Contains(others, "--offline") {
				t.Errorf("crypto-doctor arguments = %q, want no --offline", others)
			}
		})
	}
}

func TestAnOllamaViolationIsReportedOnceAndNotAsACheckThatDidNotRun(t *testing.T) {
	t.Parallel()
	d, _ := childHost(t, nil, fake.Reply{Stdout: "ERR  ollama-owner - two owners\n", ExitCode: 1})
	byName := map[string][]report.Line{}
	for _, finding := range d.children() {
		byName[finding.Line.Name] = append(byName[finding.Line.Name], finding.Line)
	}
	if extra := byName["ollama-inspection"]; len(extra) != 0 {
		t.Errorf("ollama-inspection = %v, want no line: the check ran and found the violation", extra)
	}
	// The other checkers always exit 0, so their exit 1 stays a crash.
	for _, name := range []string{"ai-tools", "agent-hook"} {
		if lines := byName[name]; len(lines) != 1 || lines[0].Level != report.Warn {
			t.Errorf("%s = %v, want one WARN about exit 1", name, lines)
		}
	}
}
