package main

import (
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// macLines returns the levels of a Mac's Homebrew lines, by name.
func macLines(commands *fake.Commands) map[string]report.Level {
	d := &doctor{
		commands: commands,
		files:    fake.NewFiles(nil),
		root:     "/checkout",
		home:     "/Users/x",
		host:     machine.Host{OS: machine.Darwin},
		env:      func(string) string { return "" },
	}
	levels := map[string]report.Level{}
	for _, finding := range d.homebrew() {
		levels[finding.Line.Name] = finding.Line.Level
	}
	return levels
}

func TestAMacWithoutHomebrewIsWarnedOnceAboutHomebrewItself(t *testing.T) {
	t.Parallel()
	levels := macLines(fake.NewCommands())
	if level, found := levels["brew"]; !found || level != report.Warn {
		t.Errorf("brew = %v (found %v), want a WARN", level, found)
	}
	if level, found := levels["brew-docker"]; found {
		t.Errorf("brew-docker = %v, want no line: there is no package list to read", level)
	}
}

func TestAMacWhosePackageListCannotBeReadSaysSo(t *testing.T) {
	t.Parallel()
	commands := fake.NewCommands()
	commands.Install("brew", fake.Reply{Stdout: "Homebrew 5.0.0", ExitCode: 1})
	if level, found := macLines(commands)["brew-docker"]; !found || level != report.Warn {
		t.Errorf("brew-docker = %v (found %v), want a WARN: the packages are unchecked", level, found)
	}
}
