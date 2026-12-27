package main

import (
	"path/filepath"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/winhost"
)

// windows reads what only a native Windows host has: the PATH the registry
// keeps, the profile deploy manages, and the copies that outrank mise.
func (d *doctor) windows() winhost.Facts {
	const machinePath = "[Environment]::GetEnvironmentVariable('Path','Machine')"
	shell := d.powershell()
	facts := winhost.Facts{
		PersistedPath: d.pathEntries(d.ask(shell, "-NoProfile", "-Command",
			"[Environment]::GetEnvironmentVariable('Path','User') + ';' + "+machinePath)),
		MachinePath: d.ask(shell, "-NoProfile", "-Command", machinePath),
		Git:         d.where("git"),
		Wsl:         d.wslProbe(),
		Profile:     d.ask("bash", d.path("scripts", "ps_profile_facts.sh")),
		AppData:     d.env("APPDATA"),
		UvToml:      d.exists(filepath.Join(d.env("APPDATA"), "uv", "uv.toml")),
		Jq:          d.has("jq"),
		Shellcheck:  d.has("shellcheck"),
		Justfile:    string(d.text(d.path("justfile")).Body),
		WinGetShims: d.names(filepath.Join(d.home, "AppData", "Local", "Microsoft", "WinGet", "Links")),
		MiseWhich:   map[string]machine.Answer{},
	}
	for _, place := range d.everyOnPath("just") {
		facts.Justs = append(facts.Justs, winhost.JustCopy{Place: place, Version: d.ask(place, "--version")})
	}
	for _, name := range winhost.ManagedCLIs() {
		facts.MiseWhich[name] = d.ask("mise", "which", name)
	}
	facts.PathEntries = d.pathEntries(facts.MachinePath)
	if root := winhost.GitRoot(facts.Git, d.ask("git", "--exec-path")); root != "" {
		facts.GitRoot = d.resolved(root)
	}
	return facts
}

// pathEntries are the entries of a PATH that PowerShell printed, and where
// they lead.
func (d *doctor) pathEntries(path machine.Answer) (entries []winhost.PathEntry) {
	for _, entry := range winhost.Entries(path) {
		entries = append(entries, winhost.PathEntry{Raw: entry, Resolved: d.resolved(entry)})
	}
	return entries
}

// powershell is how doctor reads what the registry keeps.
func (d *doctor) powershell() string {
	if d.has("powershell.exe") {
		return "powershell.exe"
	}
	return winhost.PowerShell(d.env("SYSTEMROOT"))
}

// resolved is where an entry of PATH leads, so a scoop junction and its
// versioned target count as the same directory.
func (d *doctor) resolved(entry string) string {
	target, err := d.files.Target(entry)
	if err != nil {
		return filepath.Clean(entry)
	}
	return target
}

// wslProbe asks which distros are running and what their root is mounted as.
// It never starts one: a stopped distro is none of doctor's business.
func (d *doctor) wslProbe() machine.WslProbe {
	list := d.ask("wsl.exe", "-l", "--running", "-q")
	var roots []machine.DistroRoot
	for _, distro := range machine.RunningDistros(list) {
		roots = append(roots, machine.RootOf(distro,
			d.ask("wsl.exe", "-d", distro, "-e", "findmnt", "-no", "FSTYPE,OPTIONS", "/")))
	}
	return machine.WslProbeFrom(list, roots)
}
