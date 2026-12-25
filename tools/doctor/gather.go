package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// doctor is the shell: it reads this machine through the ports, hands what it
// read to the core, and collects the lines the core decided on. Every
// judgement lives in internal/, never here.
type doctor struct {
	commands port.Commands
	files    port.Files
	// root is the checkout doctor reports about: where its scripts, its
	// built child tools and the declared configuration live.
	root string
	home string
	host machine.Host
	env  func(string) string
}

func newDoctor(root string) *doctor {
	home, _ := os.UserHomeDir()
	return &doctor{
		commands: system.Commands{},
		files:    system.Files{},
		root:     root,
		home:     home,
		host:     currentHost(),
		env:      os.Getenv,
	}
}

// currentHost says which OS doctor runs on, and whether that Linux is WSL.
// Git Bash, MSYS and Cygwin all run native Windows binaries, so Go sees
// windows there, as doctor.sh's MINGW*|MSYS*|CYGWIN* case does.
func currentHost() machine.Host {
	switch runtime.GOOS {
	case "windows":
		return machine.Host{OS: machine.Windows}
	case "darwin":
		return machine.Host{OS: machine.Darwin}
	default:
		return machine.Host{OS: machine.Linux, WSL: isWSL()}
	}
}

func isWSL() bool {
	version, err := os.ReadFile("/proc/sys/kernel/osrelease")
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(version)), "microsoft")
}

// run starts a tool and returns what it said. A tool that could not start at
// all answers with an exit code of its own, so a caller never mistakes it for
// a tool that ran.
func (d *doctor) run(name string, args ...string) port.Output {
	out, err := d.commands.Run(context.Background(), name, args...)
	if err != nil {
		return port.Output{ExitCode: 127, Stderr: err.Error()}
	}
	return out
}

func (d *doctor) has(name string) bool {
	_, err := d.commands.Look(name)
	return err == nil
}

// tool looks a command up and asks it for its version. Only the first line is
// kept: a tool that answers in several lines would otherwise print a finding
// that cannot be read back.
func (d *doctor) tool(name string, versionArgs ...string) machine.Tool {
	if !d.has(name) {
		return machine.Tool{}
	}
	out := d.run(name, versionArgs...)
	return machine.Tool{Found: true, Version: firstLine(out.Combined())}
}

func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	return strings.TrimSpace(line)
}

func (d *doctor) path(parts ...string) string {
	return filepath.Join(append([]string{d.root}, parts...)...)
}

// report gathers every finding, in the order doctor.sh prints them.
func (d *doctor) report() []machine.Finding {
	var findings []machine.Finding
	add := func(more []machine.Finding) { findings = append(findings, more...) }

	add(machine.Required("bash", d.tool("bash", "--version")))
	add(machine.Required("git", d.tool("git", "--version")))
	add(machine.Podman(d.host, d.podmanFacts()))
	add(d.podmanCompose())
	add(machine.Optional("just", d.tool("just", "--version")))
	add(machine.Optional("uv", d.tool("uv", "--version")))
	add(machine.Optional("mise", d.tool("mise", "--version")))
	add(d.homebrew())
	add(machine.Gcloud(d.host, d.tool("gcloud", "--version"), d.windowsGcloud()))
	add(machine.Pnpm(d.host, d.tool("pnpm", "--version")))
	add(machine.Optional("npm", d.tool("npm", "--version")))
	add(machine.Optional("rustc", d.tool("rustc", "--version")))
	add(machine.PathDuplicates(d.validate("validate-path-duplicates")))
	if d.host.WSL {
		add(machine.PathWindows(d.host, d.validate("validate-path-windows")))
	}
	add(machine.Zsh(d.host, d.has("zsh"), d.env("SHELL")))
	add(machine.WslClipboard(d.host, d.clipboard()))
	add(machine.NpmRogue(d.sweep("rogue_npm_globals.sh")))
	add(machine.PythonRetired(d.sweep("retired_python_tools.sh")))
	add(machine.DumpHost(d.dumpHost()))
	if d.host.OS == machine.Windows {
		add(d.windows())
	}
	add(d.children())
	return findings
}

func (d *doctor) podmanFacts() machine.PodmanFacts {
	if !d.has("podman") {
		return machine.PodmanFacts{}
	}
	facts := machine.PodmanFacts{Installed: true}
	if version := d.run("podman", "--version"); version.ExitCode == 0 {
		facts.CLIVersion = firstLine(version.Stdout)
	}
	if facts.CLIVersion == "" {
		return facts
	}
	if engine := d.run("podman", "info", "--format", "{{.Version.Version}}"); engine.ExitCode == 0 {
		facts.EngineVersion = firstLine(engine.Stdout)
	}
	if facts.EngineVersion == "" && d.host.OS == machine.Windows {
		// `machine list` only reads; it never starts a machine.
		if machines := d.run("podman", "machine", "list", "--format", "{{.Name}}"); machines.ExitCode == 0 {
			facts.MachinesListed = true
			facts.Machines = append(facts.Machines, strings.Fields(machines.Stdout)...)
		}
	}
	return facts
}

func (d *doctor) podmanCompose() []machine.Finding {
	if !d.has("podman-compose") {
		return machine.PodmanCompose(false, false, "")
	}
	out := d.run("podman-compose", "--version")
	return machine.PodmanCompose(true, out.ExitCode == 0, out.Combined())
}

func (d *doctor) homebrew() []machine.Finding {
	brew := d.tool("brew", "--version")
	return append(machine.Brew(d.host, brew),
		machine.BrewDocker(d.host, brew, d.brewPackages(brew.Found))...)
}

func (d *doctor) brewPackages(found bool) machine.BrewPackages {
	if d.host.OS != machine.Darwin || !found {
		return machine.BrewPackages{}
	}
	formulae := d.run("brew", "list", "--formula", "-1")
	casks := d.run("brew", "list", "--cask", "-1")
	if formulae.ExitCode != 0 || casks.ExitCode != 0 {
		return machine.BrewPackages{}
	}
	return machine.BrewPackages{
		Readable: true,
		Formulae: strings.Fields(formulae.Stdout),
		Casks:    strings.Fields(casks.Stdout),
	}
}

// windowsGcloud finds the Windows Cloud SDK from inside WSL. One copy per
// machine is the rule, so a WSL host reports the Windows install as a fact.
// Only the installer's own places are looked at.
func (d *doctor) windowsGcloud() string {
	if !d.host.WSL {
		return ""
	}
	patterns := []string{
		"/mnt/[a-zA-Z]/Users/*/AppData/Local/Google/Cloud SDK/google-cloud-sdk/bin/gcloud.cmd",
		"/mnt/[a-zA-Z]/Program Files*/Google/Cloud SDK/google-cloud-sdk/bin/gcloud.cmd",
	}
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			continue
		}
		for _, match := range matches {
			if exists(d.files, match) {
				return match
			}
		}
	}
	return ""
}

// validate runs one of the PATH recipes. The nested just prints its own
// "error: recipe ... failed" line on the by-design exit 2, which says nothing
// about PATH, so it is dropped.
func (d *doctor) validate(recipe string) machine.Validation {
	out := d.run("just", recipe)
	var kept []string
	for _, line := range strings.Split(strings.ReplaceAll(out.Combined(), "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "error: recipe ") && strings.Contains(line, "failed with exit code") {
			continue
		}
		kept = append(kept, line)
	}
	return machine.Validation{ExitCode: out.ExitCode, Output: strings.Join(kept, "\n")}
}

func (d *doctor) clipboard() machine.Clipboard {
	if !d.host.WSL {
		return machine.Clipboard{}
	}
	clipboard := machine.Clipboard{
		Installed:      d.has("wl-copy") && d.has("wl-paste"),
		WaylandDisplay: d.env("WAYLAND_DISPLAY"),
		RuntimeDir:     d.env("XDG_RUNTIME_DIR"),
	}
	if clipboard.WaylandDisplay != "" && clipboard.RuntimeDir != "" {
		clipboard.SocketPresent = exists(d.files, clipboard.SocketPath())
	}
	return clipboard
}

// sweep runs one of the detector scripts. A non-zero exit means it could not
// finish, and then nothing is claimed about this machine.
func (d *doctor) sweep(script string) machine.Sweep {
	out := d.run("bash", d.path("scripts", script), "detect")
	if out.ExitCode != 0 {
		return machine.Sweep{}
	}
	sweep := machine.Sweep{Ran: true}
	for _, line := range strings.Split(strings.ReplaceAll(out.Stdout, "\r\n", "\n"), "\n") {
		if strings.TrimSpace(line) != "" {
			sweep.Findings = append(sweep.Findings, line)
		}
	}
	return sweep
}

func (d *doctor) dumpHost() string {
	out := d.run("bash", d.path("scripts", "dump_host.sh"), "resolve-restore", "")
	if out.ExitCode != 0 {
		return ""
	}
	return firstLine(out.Stdout)
}

// sameFile says whether two files hold exactly the same bytes. A file that
// cannot be read is not the same as the other one.
func (d *doctor) sameFile(left, right string) bool {
	first, err := d.files.ReadFile(left)
	if err != nil {
		return false
	}
	second, err := d.files.ReadFile(right)
	if err != nil {
		return false
	}
	return bytes.Equal(first, second)
}
