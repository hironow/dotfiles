// Package shellchoice says which PowerShell Codex runs a hook with on
// Windows, and whether that shell runs a command cleanly. It follows Codex
// 0.179's shell_detect.rs, whose session shell is PowerShell whenever there
// is one.
package shellchoice

import (
	"regexp"
	"slices"
	"strings"
)

// Codex looks at these places when a name is not on PATH.
const (
	programFilesShell = `C:\Program Files\PowerShell\7\pwsh.exe`
	systemShell       = `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`
)

// Installed are the fixed places Codex looks at.
func Installed() []string { return []string{programFilesShell, systemShell} }

// Machine is what there is to choose from.
type Machine struct {
	// Named is CODEX_POWERSHELL_PATH, when a file is there.
	Named string
	// Pwsh and PowerShell are where PATH finds them, empty when it does not.
	Pwsh, PowerShell string
	// Files are the ones of Installed that are there.
	Files []string
}

// Choose is the PowerShell that Codex runs hooks with, or "" when it falls
// back to cmd.
func Choose(machine Machine) string {
	fixed := func(path string) string {
		if slices.Contains(machine.Files, path) {
			return path
		}
		return ""
	}
	named := ""
	if onDrive(machine.Named) && !storeApp(machine.Named) {
		named = machine.Named
	}
	for _, path := range []string{named, machine.Pwsh, fixed(programFilesShell), machine.PowerShell, fixed(systemShell)} {
		if path != "" {
			return path
		}
	}
	return ""
}

// onDrive reports whether path names a PowerShell from a drive's root; Codex
// takes no share.
func onDrive(path string) bool {
	return regexp.MustCompile(`(?i)^[a-z]:[\\/](?:.*[\\/])?(?:pwsh|powershell)\.exe$`).MatchString(path)
}

// storeApp reports whether path is the PowerShell of the Microsoft Store,
// which Codex's sandbox cannot run.
func storeApp(path string) bool {
	return regexp.MustCompile(`(?i)[\\/]WindowsApps[\\/](?:pwsh\.exe|powershell\.exe|microsoft\.powershell)`).MatchString(path)
}

// Probe is a command line that writes the token back when the shell hands
// its command the token on stdin, started as Codex starts a hook.
func Probe(shell, token string) []string {
	command := `$l = [Console]::In.ReadLine(); if ($l -ceq '` + token + `') { [Console]::Out.Write('` + token + `') } else { [Console]::Out.Write('stdin') }`
	return []string{shell, "-NoProfile", "-Command", command}
}

// Unready says why Codex cannot run agent-hook's launcher here, or "" when
// it can: the probe has to write the token and nothing else, because
// whatever a shell adds to a guard's answer lets the call go on.
func Unready(shell, output string, failure string, token string) string {
	switch {
	case shell == "":
		return "session: no PowerShell found, and Codex's fallback, cmd, does not run agent-hook's launcher"
	case failure != "":
		return "session " + shell + " does not run a command: " + strings.TrimSpace(failure)
	case output != token:
		return "session " + shell + " does not run a command cleanly: it adds to the output, or keeps the input"
	}
	return ""
}
