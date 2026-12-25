package piagent

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// Usage is the line a misused `jev pi` command line is shown.
const Usage = `usage: jev pi install [--egm-only] | verify-egm [<dir>] |
            egm-release --json | egm-required-paths | refresh-rtk`

// ErrUsage says the command line is not one `jev pi` takes.
//
//nolint:staticcheck // ST1005: printed to the operator as written.
var ErrUsage = errors.New(Usage)

// Command is one `jev pi` command line, as the core read it.
type Command struct {
	// Name is the subcommand.
	Name string
	// EGMOnly limits an install to the EGM bundle.
	EGMOnly bool
	// Root is the directory verify-egm checks.
	Root string
}

// ParseCommand reads a `jev pi` command line. homeBundle is the EGM bundle
// inside the Pi home, which verify-egm checks when the line names no directory.
func ParseCommand(argv []string, homeBundle string) (Command, error) {
	if len(argv) == 0 {
		return Command{}, ErrUsage
	}
	rest := argv[1:]
	switch argv[0] {
	case "install":
		for _, arg := range rest {
			if arg != "--egm-only" {
				return Command{}, ErrUsage
			}
		}
		return Command{Name: "install", EGMOnly: len(rest) > 0}, nil
	case "verify-egm":
		if len(rest) > 1 {
			return Command{}, ErrUsage
		}
		root := homeBundle
		if len(rest) == 1 {
			root = rest[0]
		}
		return Command{Name: "verify-egm", Root: root}, nil
	case "egm-release":
		if len(rest) != 1 || rest[0] != "--json" {
			return Command{}, ErrUsage
		}
		return Command{Name: "egm-release"}, nil
	case "egm-required-paths", "refresh-rtk":
		return Command{Name: argv[0]}, nil
	}
	return Command{}, ErrUsage
}

// ReleaseFrom is the release to install and where it came from: "deploy" when
// deploy resolved one for every installer, "pinned" when this checkout's pin
// stands. A caller that only follows what deploy resolved must be able to tell
// the two apart.
func ReleaseFrom(environ map[string]string) (string, string, string, error) {
	tag, commit, given, err := DeployRelease(environ)
	if err != nil {
		return "", "", "", err
	}
	if given {
		return tag, commit, "deploy", nil
	}
	pinnedTag, pinnedCommit, err := Release(environ)
	if err != nil {
		return "", "", "", err
	}
	return pinnedTag, pinnedCommit, "pinned", nil
}

// InstallPlan is what one install run does: the sources it declares, what it
// must know about the EGM bundle, and the retired declarations it clears out.
type InstallPlan struct {
	// EGMSource is the EGM package at the tag in force for this run.
	EGMSource string
	// Sources are the sources this run installs.
	Sources []string
	// Configured are the sources the Pi settings already declare.
	Configured []string
	// WantEGM says the manifest declares EGM.
	WantEGM bool
	// OldEGM are the configured EGM tags that are not the one in force.
	OldEGM []string
	// Retired are the retired declarations this run removes.
	Retired []string
	// NpmDirs are the directories, in slash form, the installed npm packages
	// of this run must have.
	NpmDirs []string
}

// errUndeclaredEGM refuses an EGM-only run of a checkout that declares no EGM.
var errUndeclaredEGM = errors.New("EGM is not declared")

// PlanInstall reads the package manifest and says what this run installs. An
// EGM-only run installs the bundle alone and leaves every other declaration,
// retired ones included, where it is.
func PlanInstall(manifest []byte, tag string, configured []string, egmOnly bool) (InstallPlan, error) {
	egmSource := EGMPackage + "@" + tag
	sources, err := Manifest(manifest, egmSource)
	if err != nil {
		return InstallPlan{}, err
	}
	wantEGM := slices.Contains(sources, egmSource)
	if egmOnly {
		if !wantEGM {
			return InstallPlan{}, errUndeclaredEGM
		}
		return InstallPlan{
			EGMSource:  egmSource,
			Sources:    []string{egmSource},
			Configured: configured,
			WantEGM:    true,
			OldEGM:     OldEGM(configured, egmSource),
		}, nil
	}
	return InstallPlan{
		EGMSource:  egmSource,
		Sources:    sources,
		Configured: configured,
		WantEGM:    wantEGM,
		OldEGM:     OldEGM(configured, egmSource),
		Retired:    RetiredConfigured(configured),
		NpmDirs:    NpmDirs(sources),
	}, nil
}

// NpmDirs are the directories, in slash form, that the npm packages among
// these sources have once they are installed.
func NpmDirs(sources []string) []string {
	var dirs []string
	for _, source := range sources {
		if name := NpmName(source); name != "" {
			dirs = append(dirs, name)
		}
	}
	return dirs
}

// InstallSteps are the `pi` calls one install run makes, in order: the retired
// declarations go first, then every declared source that is not in place, each
// preceded by the removal of the configured pin it replaces. bundleThere says
// whether the EGM bundle sits in the Pi home; a configured EGM whose bundle is
// gone is installed again.
func InstallSteps(plan InstallPlan, bundleThere bool) [][]string {
	var steps [][]string
	for _, retired := range plan.Retired {
		// The bare name also retires a pin such as npm:pi-web-access@0.37.0.
		steps = append(steps, []string{"remove", retired})
	}
	for _, source := range plan.Sources {
		if slices.Contains(plan.Configured, source) &&
			(source != plan.EGMSource || bundleThere) {
			continue
		}
		for _, replaced := range ReplacedSources(source, plan.Configured,
			plan.OldEGM, plan.EGMSource) {
			steps = append(steps, []string{"remove", replaced})
		}
		steps = append(steps, []string{"install", source})
	}
	return steps
}

// BundleGuard is the check an EGM bundle already in the Pi home gets before
// this run writes anything over it.
type BundleGuard string

// What an existing bundle is held to.
const (
	// GuardNone: there is no bundle to protect.
	GuardNone BundleGuard = "none"
	// GuardClean: `just agent-bump egm` moved the pin, so only a checkout
	// without local edits may be replaced.
	GuardClean BundleGuard = "clean"
	// GuardVerify: the pin stands, so the bundle must be the approved one.
	GuardVerify BundleGuard = "verify"
)

// GuardBundle says which check an existing EGM bundle gets.
func GuardBundle(plan InstallPlan, present bool) BundleGuard {
	if !plan.WantEGM || !present {
		return GuardNone
	}
	if len(plan.OldEGM) > 0 {
		return GuardClean
	}
	return GuardVerify
}

// UnsafeIndex reads `git ls-files -v -z` and says whether an entry is in any
// state but the ordinary cached one. A sparse, skip-worktree or
// assume-unchanged entry hides a file from the comparison, so such a checkout
// is not the approved bundle whatever the files on disk say.
func UnsafeIndex(flags string) bool {
	for _, record := range strings.Split(flags, "\x00") {
		if record != "" && record[0] != 'H' {
			return true
		}
	}
	return false
}

// OwnGuide says whether what sits at the EGM guide's path is ours to write:
// nothing, or a file that starts with our marker. A symlink never is.
func OwnGuide(placed Placed) bool {
	if placed.Link {
		return false
	}
	return !placed.File || startsWithLine(placed.Text, strings.TrimSuffix(EGMGuideMarker, "\n"))
}

// ContextNames are the Pi context files, in the order Pi itself reads them. An
// override must not hide our pointer, so the first one that exists is the one
// our block goes in.
func ContextNames() []string {
	return []string{"AGENTS.override.md", "AGENTS.md", "AGENTS.MD", "CLAUDE.md", "CLAUDE.MD"}
}

// OwnExtensions are the extensions this checkout ships, from the file names of
// its extensions directory.
func OwnExtensions(names []string) []string {
	owned := make([]string, 0, len(names))
	for _, name := range names {
		if strings.HasSuffix(name, ".ts") {
			owned = append(owned, name)
		}
	}
	return owned
}

// RetireCandidates are the extension files in the Pi home that no shipped
// source names any more.
func RetireCandidates(names, shipped []string) []string {
	var left []string
	for _, name := range names {
		if strings.HasSuffix(name, ".ts") && !slices.Contains(shipped, name) {
			left = append(left, name)
		}
	}
	return left
}

// AgentsToRender are the agent templates one run renders. An EGM-only run
// renders the EGM reviewer alone.
func AgentsToRender(names []string, egmOnly bool) []string {
	var todo []string
	for _, name := range names {
		stem, ok := strings.CutSuffix(name, ".md")
		if !ok || (egmOnly && stem != "egm-reviewer") {
			continue
		}
		todo = append(todo, name)
	}
	return todo
}

// OwnAgent says whether what sits at an agent's path is ours to write: nothing,
// or a file that carries the marker of that agent.
func OwnAgent(placed Placed, marker string) bool {
	if !placed.Link && !placed.File {
		return true
	}
	return strings.Contains(placed.Text, marker)
}

// Symlinks says whether this platform's extensions may be symlinks. Native
// Windows links need developer mode or elevation, so a copy stands in there.
func Symlinks(platform string) bool {
	return platform != "windows"
}

// RefusedKind names what a refused extension destination holds, for the line
// the operator is shown.
func RefusedKind(placed Placed) string {
	if placed.Link {
		return "unrelated extension symlink"
	}
	return "user extension"
}

// RtkVersion is the version the installed rtk reports, or an empty string when
// its answer is unusable.
func RtkVersion(code int, output string) string {
	if code != 0 {
		return ""
	}
	return regexp.MustCompile(`\d+\.\d+\.\d+`).FindString(output)
}
