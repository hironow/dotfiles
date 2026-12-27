// Package diagnosis is what doctor does with what the shell read: it knows
// which checks there are and in which order they speak, and it writes the
// report.
//
// The package is pure: values in, values out.
package diagnosis

import (
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/guards"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/npmrogue"
	"github.com/hironow/dotfiles/tools/doctor/internal/pythonretired"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
	"github.com/hironow/dotfiles/tools/doctor/internal/winhost"
)

// Facts is everything the shell read on this machine. What a check does not
// use on this host may stay empty.
type Facts struct {
	Host machine.Host
	// Versions is the answer of every tool in Versioned to `--version`.
	Versions map[string]machine.Answer
	// PodmanInfo and PodmanMachines are what `podman info` and `podman
	// machine list` said.
	PodmanInfo     machine.Answer
	PodmanMachines machine.Answer
	// Formulae and Casks are the two lists of Homebrew.
	Formulae machine.Answer
	Casks    machine.Answer
	// WindowsSDKs are those found at machine.WindowsSDKPlaces.
	WindowsSDKs []string
	// PathDuplicates and PathWindows are what the two PATH recipes said.
	PathDuplicates machine.Answer
	PathWindows    machine.Answer
	Zsh            bool
	LoginShell     string
	RuntimeDir     machine.RuntimeDir
	Clipboard      machine.Clipboard
	NpmRogue       npmrogue.Found
	PythonRetired  pythonretired.Found
	// DumpHost is the answer of scripts/dump_host.sh.
	DumpHost  machine.Answer
	Windows   winhost.Facts
	AiTooling AiTooling
	Guards    guards.Facts
	Checked   []Checked
}

// Versioned are the tools doctor asks for their version.
func Versioned() []string {
	return []string{
		"bash", "git", "podman", "podman-compose", "just", "uv", "mise", "brew", "gcloud", "pnpm", "npm", "rustc",
	}
}

// Findings are the lines about this machine, in the order they are printed.
func Findings(facts Facts) []machine.Finding {
	tool := func(name string) machine.Tool { return facts.Versions[name].Tool() }
	compose := facts.Versions["podman-compose"]
	findings := slices.Concat(
		machine.Required("bash", tool("bash")),
		machine.Required("git", tool("git")),
		machine.Podman(facts.Host, machine.PodmanFrom(facts.Versions["podman"], facts.PodmanInfo, facts.PodmanMachines)),
		machine.PodmanCompose(compose.Found, compose.Worked(), compose.Combined()),
		machine.Optional("just", tool("just")),
		machine.Optional("uv", tool("uv")),
		machine.Optional("mise", tool("mise")),
		machine.Brew(facts.Host, tool("brew")),
		machine.BrewDocker(facts.Host, tool("brew"), machine.PackagesFrom(facts.Formulae, facts.Casks)),
		machine.Gcloud(facts.Host, tool("gcloud"), machine.WindowsSDK(facts.WindowsSDKs)),
		machine.Pnpm(facts.Host, tool("pnpm")),
		machine.Optional("npm", tool("npm")),
		machine.Optional("rustc", tool("rustc")),
		machine.PathDuplicates(machine.ValidationFrom(facts.PathDuplicates)),
		machine.PathWindows(facts.Host, machine.ValidationFrom(facts.PathWindows)),
		machine.Zsh(facts.Host, facts.Zsh, facts.LoginShell),
		machine.WslRuntimeDir(facts.Host, facts.RuntimeDir),
		machine.WslClipboard(facts.Host, facts.Clipboard),
		machine.NpmRogue(facts.NpmRogue.Sweep()),
		machine.PythonRetired(facts.PythonRetired.Sweep()),
		machine.DumpHost(facts.DumpHost.Said()),
	)
	if facts.Host.OS == machine.Windows {
		findings = append(findings, winhost.Report(facts.Windows)...)
	}
	findings = append(findings, AiToolLines(facts.AiTooling)...)
	findings = append(findings, guards.Report(facts.Guards)...)
	for _, checked := range facts.Checked {
		findings = append(findings, checked.findings()...)
	}
	return findings
}

// Freshness is doctor's one finding about itself. An old build runs -- a
// machine that cannot build is exactly where diagnosing matters -- but it
// says so first. Without the source to match, nothing is claimed.
func Freshness(source string, matches bool) []machine.Finding {
	if source == "" || matches {
		return nil
	}
	return []machine.Finding{{Line: report.Line{
		Level:  report.Warn,
		Name:   "doctor-build",
		Detail: "this build is older than the checkout -- run: just doctor-build",
	}}}
}

// Whole is the text of a whole report, with the summary at its end, and
// doctor's exit code.
func Whole(findings []machine.Finding) (text string, exitCode int) {
	text, tally := written(findings)
	return text + tally.Summary() + "\n", tally.ExitCode()
}

// OneCheck is the text of one check and nothing else, and its exit code.
func OneCheck(findings []machine.Finding) (text string, exitCode int) {
	text, tally := written(findings)
	return text, tally.CheckerExitCode()
}

func written(findings []machine.Finding) (string, report.Tally) {
	var text strings.Builder
	lines := make([]report.Line, 0, len(findings))
	for _, finding := range findings {
		lines = append(lines, finding.Line)
		for _, line := range append([]string{finding.Line.String()}, finding.Notes...) {
			text.WriteString(line + "\n")
		}
	}
	return text.String(), report.Count(lines)
}
