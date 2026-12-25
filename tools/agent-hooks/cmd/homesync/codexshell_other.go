//go:build !windows

package main

// codexShell is the shell that Codex runs a hook with.
type codexShell struct{}

// Unready keeps Codex on its scripts here: scripts/agent_hook_sync.py wires
// the homes of macOS and Linux, and checks both of Codex's shells there.
func (codexShell) Unready() string {
	return "homesync does not know Codex's shell on this system yet"
}
