// Package machine decides what this host's tools and settings mean. It takes
// what the shell gathered -- a version string, an exit code, the answer of a
// probe -- and returns the lines doctor prints. It reads nothing itself.
//
// Two rules shape every decision here. A check that means nothing on this OS
// prints no line at all, and nothing that was not actually established is
// reported as a pass: a sweep that could not run says so.
package machine

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// OS is the kind of host doctor runs on.
type OS int

const (
	// Linux covers a bare Linux box and a WSL distro.
	Linux OS = iota
	Darwin
	// Windows is native Windows, reached through Git Bash or directly.
	Windows
)

func (o OS) String() string {
	switch o {
	case Darwin:
		return "darwin"
	case Windows:
		return "windows"
	default:
		return "linux"
	}
}

// Host is the little every check needs to know about where it runs.
type Host struct {
	OS OS
	// WSL is a Linux host whose kernel is Microsoft's.
	WSL bool
}

// HostOf reads the host from Go's name of the system and the release of its
// kernel. Git Bash, MSYS and Cygwin all run native Windows binaries, so they
// are Windows.
func HostOf(system, kernelRelease string) Host {
	switch system {
	case "windows":
		return Host{OS: Windows}
	case "darwin":
		return Host{OS: Darwin}
	default:
		return Host{OS: Linux, WSL: strings.Contains(strings.ToLower(kernelRelease), "microsoft")}
	}
}

// Finding is one line, with the text doctor prints under it. The notes are
// fix commands and a checker's own output: they carry no level, so a reader
// of the protocol skips them.
type Finding struct {
	Line  report.Line
	Notes []string
}

func one(level report.Level, name, detail string, notes ...string) []Finding {
	return []Finding{{Line: report.Line{Level: level, Name: name, Detail: detail}, Notes: notes}}
}

// Tool is what the shell found out about one command.
type Tool struct {
	Found bool
	// Version is the first line of a tool that worked, and Failure what one
	// that did not said about it.
	Version string
	Failure string
}

// onPath is the line of a tool that is there: its version, or why it does not
// work.
func onPath(broken report.Level, name string, tool Tool) []Finding {
	if tool.Failure != "" {
		return one(broken, name, "does not work: "+tool.Failure)
	}
	return one(report.OK, name, tool.Version)
}

// Required reports a tool nothing in this repository works without.
func Required(name string, tool Tool) []Finding {
	if !tool.Found {
		return one(report.Err, name, "missing")
	}
	return onPath(report.Err, name, tool)
}

// Optional reports a tool the work goes on without.
func Optional(name string, tool Tool) []Finding {
	if !tool.Found {
		return one(report.Warn, name, "missing")
	}
	return onPath(report.Warn, name, tool)
}

// PodmanFacts is what was read about the container stack, without starting
// anything: `podman --version`, `podman info`, and the machine list.
type PodmanFacts struct {
	Installed bool
	// CLIVersion is the whole `podman --version` line, empty when it could
	// not be read at all.
	CLIVersion string
	// EngineVersion is the selected engine's version, empty when no engine
	// answered.
	EngineVersion string
	// MachinesListed says whether `podman machine list` could be read;
	// Machines holds its names.
	MachinesListed bool
	Machines       []string
}

// PodmanFrom reads the answers of `podman --version`, `podman info` and
// `podman machine list`. The last one only reads; it never starts a machine.
func PodmanFrom(version, info, machines Answer) PodmanFacts {
	facts := PodmanFacts{
		Installed: version.Found, CLIVersion: version.Said(), EngineVersion: info.Said(),
		MachinesListed: machines.Worked(),
	}
	if facts.MachinesListed {
		facts.Machines = strings.Fields(machines.Stdout)
	}
	return facts
}

// Podman judges the container stack. Podman 5+ is required (ADR-0067), and
// native Windows may keep the CLI with no machine at all and run the managed
// containers inside WSL (ADR-0077), which is a fact, not a problem.
func Podman(host Host, facts PodmanFacts) []Finding {
	switch {
	case !facts.Installed:
		return one(report.Err, "podman", "missing; run just podman-install")
	case facts.CLIVersion == "":
		return one(report.Err, "podman", "cannot read CLI version; check native installation and PATH")
	}
	major, known := cliMajor(facts.CLIVersion)
	if !known {
		return one(report.Err, "podman", "unrecognized CLI version; Podman 5+ is required")
	}
	if major < 5 {
		return one(report.Err, "podman", facts.CLIVersion+"; native Podman 5+ is required")
	}
	if facts.EngineVersion == "" {
		return podmanWithoutEngine(host, facts)
	}
	engine, known := majorOf(facts.EngineVersion)
	if !known {
		return one(report.Err, "podman", "selected engine version is unreadable")
	}
	if engine < 5 {
		return one(report.Err, "podman", "selected engine "+facts.EngineVersion+"; Podman 5+ is required")
	}
	return one(report.OK, "podman", facts.CLIVersion+"; selected engine "+facts.EngineVersion+" reachable")
}

func podmanWithoutEngine(host Host, facts PodmanFacts) []Finding {
	if host.OS == Windows && facts.MachinesListed && len(facts.Machines) == 0 {
		return one(report.Info, "podman",
			"CLI 5+ present; no Podman machine on native Windows (a machine is set up separately)")
	}
	return one(report.Warn, "podman",
		"CLI 5+ present, selected engine unavailable; operator activation is separate")
}

// cliMajor reads `podman version 5.7.1`. On Windows it calls itself
// podman.exe.
func cliMajor(line string) (int, bool) {
	words := strings.Fields(line)
	if len(words) < 3 || strings.TrimSuffix(words[0], ".exe") != "podman" || words[1] != "version" {
		return 0, false
	}
	return majorOf(words[2])
}

func majorOf(version string) (int, bool) {
	text, _, dotted := strings.Cut(version, ".")
	major, err := strconv.Atoi(text)
	return major, dotted && err == nil
}

// Brew reports Homebrew where it is used: macOS needs it, Linux may have it,
// and native Windows never uses it, so it gets no line there.
func Brew(host Host, tool Tool) []Finding {
	switch {
	case host.OS == Windows:
		return nil
	case tool.Found:
		return onPath(report.Warn, "brew", tool)
	case host.OS == Linux:
		return one(report.Info, "brew", "not installed (optional on Linux; Brewfile steps are skipped)")
	default:
		return one(report.Warn, "brew", "missing")
	}
}

// BrewPackages is what Homebrew says it has installed.
type BrewPackages struct {
	// Readable is false when either list could not be read; then nothing is
	// claimed about Docker packages.
	Readable bool
	Formulae []string
	Casks    []string
}

// PackagesFrom reads what `brew list` said about both kinds of package.
func PackagesFrom(formulae, casks Answer) BrewPackages {
	if !formulae.Worked() || !casks.Worked() {
		return BrewPackages{}
	}
	return BrewPackages{
		Readable: true, Formulae: strings.Fields(formulae.Stdout), Casks: strings.Fields(casks.Stdout),
	}
}

// dockerPackages are the Homebrew packages ADR-0067 does not allow. The
// `docker` formula alone is the client, not a runtime, and is allowed; the
// cask of the same name is not. repo-lint holds the same list for the
// Brewfile.
func dockerPackages() []string {
	return []string{
		"docker", "docker-buildx", "docker-compose", "docker-credential-helper",
		"docker-desktop", "orbstack",
	}
}

// BrewDocker names the disallowed Docker packages of a macOS machine,
// together with the command that removes them. A machine without Homebrew has
// no packages to name, and Brew has already reported that it is missing.
func BrewDocker(host Host, brew Tool, packages BrewPackages) []Finding {
	if host.OS != Darwin || !brew.Found {
		return nil
	}
	if !packages.Readable {
		return one(report.Warn, "brew-docker", "cannot list Homebrew packages; Docker packages are unchecked")
	}
	var found, fixes []string
	for _, kind := range []struct {
		name      string
		installed []string
	}{{"formula", packages.Formulae}, {"cask", packages.Casks}} {
		var hits []string
		for _, pkg := range kind.installed {
			if kind.name == "formula" && pkg == "docker" {
				continue // the client, not a runtime
			}
			if slices.Contains(dockerPackages(), pkg) {
				hits = append(hits, pkg)
			}
		}
		if len(hits) > 0 {
			found = append(found, hits...)
			fixes = append(fixes, "brew uninstall --"+kind.name+" "+strings.Join(hits, " "))
		}
	}
	if len(found) == 0 {
		return one(report.OK, "brew-docker", "no disallowed Docker packages in Homebrew")
	}
	return one(report.Warn, "brew-docker", fmt.Sprintf(
		"Homebrew has %s (ADR 0067: use Podman); a new dump would fail repo-lint: %s",
		strings.Join(found, " "), strings.Join(fixes, "; ")))
}

// WindowsSDKPlaces are where the installer of the Cloud SDK puts it on
// Windows, as patterns below /mnt, where WSL has the drives.
func WindowsSDKPlaces() []string {
	return []string{
		"[a-zA-Z]/Users/*/AppData/Local/Google/Cloud SDK/google-cloud-sdk/bin/gcloud.cmd",
		"[a-zA-Z]/Program Files*/Google/Cloud SDK/google-cloud-sdk/bin/gcloud.cmd",
	}
}

// WindowsSDK is the one doctor names of those found below /mnt.
func WindowsSDK(found []string) string {
	if len(found) == 0 {
		return ""
	}
	return "/mnt/" + found[0]
}

// Gcloud reports the Cloud SDK. One copy per machine is the rule, so a WSL
// host that reaches the Windows SDK states that as a fact instead of asking
// for a second install (ADR-0066).
func Gcloud(host Host, tool Tool, windowsSDK string) []Finding {
	if tool.Found {
		return onPath(report.Warn, "gcloud", tool)
	}
	if host.WSL && windowsSDK != "" {
		return one(report.Info, "gcloud",
			"not in WSL; Windows has "+windowsSDK+" (gcloud is used from Windows)")
	}
	return one(report.Warn, "gcloud", "missing")
}

// Pnpm reports pnpm, which comes per repository from corepack (ADR-0017).
// Native Windows uses none (ADR-0070) and gets no line.
func Pnpm(host Host, tool Tool) []Finding {
	if host.OS == Windows {
		return nil
	}
	return Optional("pnpm", tool)
}

// Validation is one run of a `just validate-path-*` recipe.
type Validation struct {
	ExitCode int
	// Output is what the recipe printed, already stripped of the nested
	// just wrapper's own error line.
	Output string
}

// ValidationFrom reads the answer of such a recipe. The nested just prints
// its own "error: recipe ... failed" line on the by-design exit 2, which says
// nothing about PATH, so it is dropped.
func ValidationFrom(answer Answer) Validation {
	kept := slices.DeleteFunc(Lines(answer.Combined()), func(line string) bool {
		return strings.HasPrefix(line, "error: recipe ") && strings.Contains(line, "failed with exit code")
	})
	return Validation{ExitCode: answer.ExitCode, Output: strings.Join(kept, "\n")}
}

// PathDuplicates reports duplicate command names on PATH. Exit 2 is the
// recipe's answer for findings; any other non-zero exit is a validator that
// did not finish, which is never reported as a clean PATH.
func PathDuplicates(run Validation) []Finding {
	switch run.ExitCode {
	case 0:
		return one(report.OK, "PATH", "no duplicate command names")
	case 2:
		return one(report.Warn, "PATH", "duplicate command names found", notes(run.Output)...)
	default:
		return one(report.Warn, "PATH", "validation error", notes(run.Output)...)
	}
}

// PathWindows reports Windows directories leaking into PATH. Only WSL mounts
// the Windows drives under /mnt, so the check exists only there.
func PathWindows(host Host, run Validation) []Finding {
	if !host.WSL {
		return nil
	}
	switch run.ExitCode {
	case 0:
		return one(report.OK, "PATH-windows", "no /mnt Windows leakage")
	case 2:
		return one(report.Warn, "PATH-windows", "Windows dirs leaking into PATH", notes(run.Output)...)
	default:
		return one(report.Warn, "PATH-windows", "validation error", notes(run.Output)...)
	}
}

func notes(output string) []string {
	var kept []string
	for _, line := range Lines(output) {
		if strings.TrimSpace(line) != "" {
			kept = append(kept, line)
		}
	}
	return kept
}

// Zsh reports the supported interactive shell. It is a Linux and WSL rule:
// macOS ships zsh as the login shell, and Windows uses none.
func Zsh(host Host, found bool, loginShell string) []Finding {
	if host.OS != Linux {
		return nil
	}
	if !found {
		return one(report.Warn, "zsh",
			`not installed -- run: sudo apt-get install -y zsh && chsh -s "$(command -v zsh)"`)
	}
	if shellName(loginShell) != "zsh" {
		shell := loginShell
		if shell == "" {
			shell = "unknown"
		}
		return one(report.Warn, "zsh", "login shell is "+shell+" -- run: chsh -s $(command -v zsh)")
	}
	return one(report.OK, "zsh", "login shell "+loginShell)
}

func shellName(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[i+1:]
	}
	return path
}

// RuntimeDir is the runtime directory of the user who runs doctor. Rootless
// Podman and the user's own services need it.
type RuntimeDir struct {
	UID     int
	Present bool
}

// Path is where systemd puts it.
func (r RuntimeDir) Path() string { return "/run/user/" + strconv.Itoa(r.UID) }

// WslRuntimeDir reports a WSL user without a runtime directory. Only a login
// session or a user manager that lingers makes it, and what starts a distro in
// the background does not log in. Root's Podman does not need it.
func WslRuntimeDir(host Host, dir RuntimeDir) []Finding {
	switch {
	case !host.WSL || dir.UID == 0:
		return nil
	case dir.Present:
		return one(report.OK, "wsl-runtime-dir", dir.Path()+" is there")
	default:
		return one(report.Warn, "wsl-runtime-dir", dir.Path()+
			" is missing: there is no login session, so rootless Podman and the services of this user fail"+
			` -- run: sudo loginctl enable-linger "$(id -un)"`)
	}
}

// Clipboard is what was found about WSLg's clipboard tools. Nothing here
// reads or writes the clipboard: presence is a prerequisite, not proof that a
// copy works.
type Clipboard struct {
	// Installed is true when both wl-copy and wl-paste are on PATH.
	Installed      bool
	WaylandDisplay string
	RuntimeDir     string
	// SocketPresent is true when the Wayland socket the two name is there.
	SocketPresent bool
}

// WslClipboard reports the clipboard tools of a WSL session.
func WslClipboard(host Host, clipboard Clipboard) []Finding {
	if !host.WSL {
		return nil
	}
	switch {
	case !clipboard.Installed:
		return one(report.Warn, "wsl-clipboard",
			"wl-copy/wl-paste missing -- run: sudo apt-get update && sudo apt-get install -y wl-clipboard")
	case clipboard.WaylandDisplay == "" || clipboard.RuntimeDir == "":
		return one(report.Warn, "wsl-clipboard",
			"tools installed, but WAYLAND_DISPLAY/XDG_RUNTIME_DIR missing -- open a WSLg-enabled session")
	case !clipboard.SocketPresent:
		return one(report.Warn, "wsl-clipboard",
			"tools installed, but Wayland socket missing -- check WSLg and session environment")
	default:
		return one(report.OK, "wsl-clipboard",
			"wl-copy/wl-paste installed; Wayland socket present (UI copy not tested)")
	}
}

// SocketPath is where the Wayland socket of a session is, given what the two
// environment variables say. An absolute display names the socket itself.
func (c Clipboard) SocketPath() string {
	if strings.HasPrefix(c.WaylandDisplay, "/") {
		return c.WaylandDisplay
	}
	return c.RuntimeDir + "/" + c.WaylandDisplay
}

// Sweep is one search for what should not be on this machine.
type Sweep struct {
	Findings []string
	// Unanswered says what could not be looked at, and why. Nothing is
	// claimed about it.
	Unanswered []string
}

// NpmRogue reports npm-global copies of the AI CLIs that shadow the
// mise-managed ones on PATH.
func NpmRogue(sweep Sweep) []Finding {
	return swept(sweep, sweepText{
		name:  "npm-rogue",
		unran: "could not scan the node versions of mise",
		clean: "no rogue npm-global AI CLIs shadowing mise",
		found: "%d rogue npm-global AI CLI install(s) shadow mise -- run: just prune-rogue-npm-globals",
	})
}

// PythonRetired reports the Python tools ADR-0044 retired.
func PythonRetired(sweep Sweep) []Finding {
	return swept(sweep, sweepText{
		name:  "python-retired",
		unran: "could not scan for retired Python tools",
		clean: "no retired Python tools (mypy / pyright / duplicate ruff) on this machine",
		found: "%d retired Python tool artefact(s) (ADR 0044) -- run: just prune-retired-python-tools",
	})
}

type sweepText struct {
	name  string
	unran string
	clean string
	found string
}

func swept(sweep Sweep, text sweepText) []Finding {
	var findings []Finding
	if len(sweep.Findings) > 0 {
		listed := make([]string, 0, len(sweep.Findings))
		for _, finding := range sweep.Findings {
			listed = append(listed, "    "+finding)
		}
		findings = one(report.Warn, text.name, fmt.Sprintf(text.found, len(sweep.Findings)), listed...)
	}
	if len(sweep.Unanswered) > 0 {
		findings = append(findings,
			one(report.Warn, text.name, text.unran+": "+strings.Join(sweep.Unanswered, "; "))...)
	}
	if len(findings) == 0 {
		return one(report.OK, text.name, text.clean)
	}
	return findings
}

// DumpHost reports the host alias the restore recipes read (ADR-0030). It is
// a warning, not an error: only those recipes depend on it.
func DumpHost(alias string) []Finding {
	if alias == "" {
		return one(report.Warn, "dump-host",
			"cannot resolve the dump host alias; add-scoop/add-brew/add-gcloud would fail "+
				"-- run: just set-host <alias> (or export DOTFILES_HOST)")
	}
	return one(report.OK, "dump-host", "restores from dump/"+alias)
}

// DistroRoot is one running WSL distro and what findmnt said about its root.
type DistroRoot struct {
	Distro string
	// Mount is `FSTYPE OPTIONS` as findmnt printed it, empty when the probe
	// gave no answer.
	Mount string
}

// WslProbe is what wsl.exe answered, without ever starting a distro.
type WslProbe struct {
	// Listed is false when the running distros could not be listed at all.
	Listed bool
	Roots  []DistroRoot
}

// RunningDistros reads the names `wsl.exe -l --running -q` prints. One line is
// one name, and a name may hold spaces.
func RunningDistros(list Answer) []string {
	if !list.Worked() {
		return nil
	}
	var names []string
	for _, line := range Lines(wideText(list.Stdout)) {
		if name := strings.TrimSpace(line); name != "" {
			names = append(names, name)
		}
	}
	return names
}

// RootOf reads what findmnt said about the root of a distro.
func RootOf(distro string, mount Answer) DistroRoot {
	return DistroRoot{Distro: distro, Mount: strings.TrimSpace(wideText(mount.Stdout))}
}

// WslProbeFrom puts the two together. A machine without wsl.exe has no distro
// to list.
func WslProbeFrom(list Answer, roots []DistroRoot) WslProbe {
	return WslProbe{Listed: list.Worked() || !list.Found, Roots: roots}
}

// wideText reads what wsl.exe prints: UTF-16LE, which for the names and
// mount options doctor looks at is the ASCII bytes with a zero between them.
func wideText(text string) string { return strings.ReplaceAll(text, "\x00", "") }

// WslRoots reports the root filesystem of each running distro. A corrupted
// vhdx makes WSL boot a distro on a read-only overlay: shells open, writes
// vanish. Only already-running distros are looked at.
func WslRoots(host Host, probe WslProbe) []Finding {
	if host.OS != Windows {
		return nil
	}
	if !probe.Listed {
		return one(report.Info, "wsl-ext4", "not checked: wsl.exe could not list the running distros")
	}
	var findings []Finding
	for _, root := range probe.Roots {
		if strings.HasPrefix(root.Distro, "docker-desktop") {
			continue
		}
		findings = append(findings, distroRoot(root)...)
	}
	return findings
}

func distroRoot(root DistroRoot) []Finding {
	name := "wsl-ext4-" + root.Distro
	if strings.TrimSpace(root.Mount) == "" {
		return one(report.Info, name, "'/' not checked: wsl.exe gave no answer")
	}
	fields := strings.Fields(root.Mount)
	fstype := fields[0]
	// Judge the first option only: a healthy root carries errors=remount-ro
	// later in the option string.
	option := ""
	if len(fields) > 1 {
		option, _, _ = strings.Cut(fields[1], ",")
	}
	switch {
	case fstype == "ext4" && option == "rw":
		return one(report.OK, name, "'/' is ext4 rw")
	case fstype == "overlay", fstype == "tmpfs", fstype == "ext4" && option == "ro":
		return one(report.Warn, name,
			"'/' is '"+root.Mount+"' -- read-only fallback (ext4 corruption?)",
			"    Diagnose + repair runbook: just wsl-fsck")
	default:
		// doctor.sh prints no line at all here, so an answer nobody
		// foresaw looks like a check that passed.
		return one(report.Info, name, "'/' is '"+root.Mount+"' -- an answer this check does not judge")
	}
}

// PodmanCompose reports the Compose provider. Being on PATH is not enough:
// the provider runs inside its mise-managed environment, and a broken one
// fails only when it is called.
func PodmanCompose(found, ran bool, output string) []Finding {
	switch {
	case !found:
		return one(report.Err, "podman-compose", "missing; install the declared mise tool")
	case !ran:
		return one(report.Err, "podman-compose", "provider cannot run; check its mise-managed environment")
	default:
		return one(report.OK, "podman-compose", onOneLine(output))
	}
}

// onOneLine keeps every line of a version answer in one finding:
// podman-compose names podman's version first and its own after it.
func onOneLine(output string) string {
	var kept []string
	for _, line := range Lines(output) {
		if trimmed := strings.TrimSpace(line); trimmed != "" {
			kept = append(kept, trimmed)
		}
	}
	return strings.Join(kept, "; ")
}
