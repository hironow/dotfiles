package main

import (
	"path/filepath"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/winhost"
)

// miseManagedClis are the CLIs mise owns and a WinGet install would shadow.
var miseManagedClis = []string{"codex", "claude", "copilot", "pi", "rtk", "headroom"}

// windows gathers what only a native Windows host has: the PATH the registry
// keeps, the profile deploy manages, and the copies that outrank mise.
func (d *doctor) windows() []machine.Finding {
	persisted, machinePath := d.persistedPaths()
	gitExe, gitRoot := d.gitInstall()

	var findings []machine.Finding
	add := func(more []machine.Finding) { findings = append(findings, more...) }

	add(winhost.MachinePath(machinePath))
	add(winhost.GitInstall(gitExe, gitRoot))
	if gitRoot != "" {
		add(winhost.Cygpath(persisted, filepath.Join(gitRoot, "usr", "bin")))
		add(winhost.GitCmd(persisted, filepath.Join(gitRoot, "cmd")))
		add(winhost.BashShadow(d.pathEntries(machinePath), filepath.Join(gitRoot, "bin")))
	}
	add(machine.WslRoots(d.host, d.wslProbe()))
	add(d.profileLines())
	add(winhost.UvHardening(d.uvHardened()))
	add(winhost.UnixClis(d.has("jq"), d.has("shellcheck")))
	add(winhost.WinGetShadow(d.winGetLinks(), d.miseManaged()))
	return findings
}

// powershell is how doctor reads what the registry keeps. It takes the
// absolute path when powershell.exe is not on PATH: a session born from a
// broken Machine PATH has no System32 at all, and doctor must keep working
// exactly then.
func (d *doctor) powershell() string {
	if d.has("powershell.exe") {
		return "powershell.exe"
	}
	root := d.env("SYSTEMROOT")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
}

// persistedPaths reads the PATH a fresh session is born with: the User and
// Machine ones together, and the Machine one on its own.
func (d *doctor) persistedPaths() (persisted, machinePath string) {
	shell := d.powershell()
	both := d.run(shell, "-NoProfile", "-Command",
		"[Environment]::GetEnvironmentVariable('Path','User') + ';' + [Environment]::GetEnvironmentVariable('Path','Machine')")
	only := d.run(shell, "-NoProfile", "-Command",
		"[Environment]::GetEnvironmentVariable('Path','Machine')")
	return cleanPath(both.Stdout), cleanPath(only.Stdout)
}

func cleanPath(value string) string {
	return strings.TrimSpace(strings.ReplaceAll(value, "\r", ""))
}

// gitInstall is the git on PATH and the Git for Windows install that owns it.
// The path of a shim (scoop's, for one) says nothing about the install, so
// that git is asked where its own programs are.
func (d *doctor) gitInstall() (exe, root string) {
	exe, err := d.commands.Look("git")
	if err != nil {
		return "", ""
	}
	if root := winhost.GitRootFrom(exe); root != "" {
		return exe, root
	}
	return exe, winhost.GitRootFromExecPath(d.run("git", "--exec-path").Stdout)
}

// pathEntries resolves each entry of the Machine PATH, so a scoop junction
// and its versioned target count as the same directory.
func (d *doctor) pathEntries(machinePath string) []winhost.PathEntry {
	raw := winhost.SplitPath(machinePath)
	entries := make([]winhost.PathEntry, 0, len(raw))
	for _, entry := range raw {
		resolved, err := filepath.EvalSymlinks(entry)
		if err != nil {
			resolved = filepath.Clean(entry)
		}
		entries = append(entries, winhost.PathEntry{Raw: entry, Resolved: resolved})
	}
	return entries
}

// wslProbe asks which distros are running and what their root is mounted as.
// It never starts one: a stopped distro is none of doctor's business.
func (d *doctor) wslProbe() machine.WslProbe {
	if !d.has("wsl.exe") {
		return machine.WslProbe{Listed: true}
	}
	list := d.run("wsl.exe", "-l", "--running", "-q")
	if list.ExitCode != 0 {
		return machine.WslProbe{}
	}
	probe := machine.WslProbe{Listed: true}
	for _, distro := range winhost.RunningDistros(wideText(list.Stdout)) {
		root := d.run("wsl.exe", "-d", distro, "-e", "findmnt", "-no", "FSTYPE,OPTIONS", "/")
		probe.Roots = append(probe.Roots, machine.DistroRoot{
			Distro: distro,
			Mount:  strings.TrimSpace(wideText(root.Stdout)),
		})
	}
	return probe
}

// wideText reads what wsl.exe prints: UTF-16LE, which for the names and
// mount options doctor looks at is the ASCII bytes with a zero between them.
func wideText(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\x00", ""), "\r", "")
}

// profileLines reports the state of the PowerShell profile deploy manages.
// scripts/ps_profile_facts.sh does the reading, because the text of the
// managed blocks belongs to the side that writes them, and doctor must not
// keep a second copy of it. When that script does not answer, doctor says so
// and claims nothing about the blocks it never saw.
func (d *doctor) profileLines() []machine.Finding {
	out := d.run("bash", d.path("scripts", "ps_profile_facts.sh"))
	facts := map[string]string{}
	for _, line := range strings.Split(strings.ReplaceAll(out.Stdout, "\r\n", "\n"), "\n") {
		key, value, found := strings.Cut(line, "=")
		if found {
			facts[key] = value
		}
	}
	answer, unreadable := winhost.ProfileFacts(out.ExitCode, facts, d.sameFile(
		d.path("config", "mise", "config.toml"),
		filepath.Join(d.home, ".config", "mise", "config.toml")))
	if len(unreadable) > 0 {
		return unreadable
	}
	findings := winhost.Deployed(answer.State)
	findings = append(findings, winhost.ProfileMiseUnclosed(answer.MiseUnclosed, answer.Profile)...)
	return append(findings, winhost.ProfileLegacy(answer.Profile, answer.Legacy, answer.LegacyHasBlocks)...)
}

// uvHardened says whether the uv configuration native Windows uv reads is
// there: %APPDATA%\uv\uv.toml, not ~/.config/uv.
func (d *doctor) uvHardened() bool {
	appData := d.env("APPDATA")
	return appData != "" && exists(d.files, filepath.Join(appData, "uv", "uv.toml"))
}

// winGetLinks are the shims WinGet put on PATH, by the name they answer to.
func (d *doctor) winGetLinks() []string {
	links := filepath.Join(d.home, "AppData", "Local", "Microsoft", "WinGet", "Links")
	var found []string
	for _, name := range miseManagedClis {
		// Windows runs claude.exe, and that is the name WinGet writes.
		// The shell version asked `[ -e "$links/claude" ]`, which Git
		// Bash answers for claude.exe as well.
		if exists(d.files, filepath.Join(links, name)) ||
			exists(d.files, filepath.Join(links, name+".exe")) {
			found = append(found, name)
		}
	}
	return found
}

// miseManaged are the CLIs mise really holds on this machine.
func (d *doctor) miseManaged() []string {
	if !d.has("mise") {
		return nil
	}
	var managed []string
	for _, name := range miseManagedClis {
		if d.run("mise", "which", name).ExitCode == 0 {
			managed = append(managed, name)
		}
	}
	return managed
}
