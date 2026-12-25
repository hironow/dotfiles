// Package binarypath says which program paths a registration may name for
// agent-hook: a home's stable link, and a release where a definition allows
// one. The renderer refuses every other path, and the ownership rule takes
// every other path for its user's.
package binarypath

import (
	"errors"
	"regexp"
	"slices"
	"strings"
)

// ownedPath is sync's _STABLE_PATH and _AGENT_HOOK_PATH
// (scripts/sync_agents.py), by the registration's layouts: a home's stable
// link, or a release, below a dotfiles/ directory named by whole segments.
// Both sides must accept exactly the same paths; the render corpus holds
// them to it.
func ownedPath(layouts []string) string {
	var alternatives []string
	for _, layout := range layouts {
		switch layout {
		case "stable":
			alternatives = append(alternatives, `current/[a-z0-9-]+`)
		case "release":
			alternatives = append(alternatives, `releases/[0-9a-f]{12,}`)
		}
	}
	return `/(?:[^/]+/)*dotfiles/agent-hooks/(?:` + strings.Join(alternatives, "|") + `)/agent-hook`
}

// OnDrive reports whether path starts at a drive's root, as an absolute path
// on Windows does. A share is not on a drive.
func OnDrive(path string) bool { return regexp.MustCompile(`^[A-Za-z]:[/\\]`).MatchString(path) }

// Check says why a registration may not name binary, or nil. os is the
// target's name (linux, darwin, windows), shell is how the harness runs the
// path (exec, sh, cmd, powershell), and layouts are the places a definition
// allows (stable, release).
func Check(binary, os, shell string, layouts []string) error {
	for _, char := range binary {
		if char <= 0x1f || char == 0x7f {
			return errors.New("binary path contains a control character")
		}
	}
	owned := ownedPath(layouts)
	path, layout := binary, regexp.MustCompile(`^`+owned+`$`)
	if os == "windows" {
		if !OnDrive(path) {
			return errors.New("windows binary path must be absolute with a drive letter; UNC paths are refused")
		}
		if !strings.HasSuffix(path, ".exe") {
			return errors.New("windows binary path must end in .exe")
		}
		// A Windows path reads `\` as `/`; on POSIX `\` is a filename character.
		path, layout = strings.ReplaceAll(path, `\`, "/"), regexp.MustCompile(`^[A-Za-z]:`+owned+`\.exe$`)
	} else {
		if !strings.HasPrefix(path, "/") {
			return errors.New("POSIX binary path must be absolute")
		}
		if strings.HasSuffix(path, ".exe") {
			return errors.New("POSIX binary path must not end in .exe")
		}
	}
	switch shell {
	case "exec":
		if strings.Contains(binary, "${") {
			return errors.New("exec binary path contains a Claude placeholder (${)")
		}
	case "cmd":
		if strings.ContainsAny(binary, "%!\"") {
			return errors.New("cmd binary path contains %, !, or a double quote")
		}
	case "powershell":
		if strings.ContainsAny(binary, "‘’‚‛*?[]") {
			return errors.New("PowerShell binary path contains a smart quote or wildcard")
		}
	}
	if !layout.MatchString(path) {
		if slices.Contains(layouts, "release") {
			return errors.New("binary path must use dotfiles/agent-hooks/releases/<12+ lowercase hex>/agent-hook or current/<home>/agent-hook (suffix by OS)")
		}
		return errors.New("binary path must use dotfiles/agent-hooks/current/<home>/agent-hook (suffix by OS), the home's stable link")
	}
	return nil
}
