package logsink

import (
	"path/filepath"
	"runtime"
)

// PrivateDir is the sink's own directory under Base/dotfiles. It holds the
// day files and the salt, and nothing else.
//
// Windows has one root for state and for data, so Base and hookrelease's
// dataRoot both start at LOCALAPPDATA, and `dotfiles/agent-hooks` would be
// one directory for the log and for the releases. The Windows sink writes
// an access list of its own on the directory it opens, and Windows hands an
// inheritable list down to everything already inside it, so sharing the name
// would rewrite every release's access list too. Hence a name of its own
// there. POSIX keeps the name it has: XDG_STATE_HOME and XDG_DATA_HOME are
// different roots, and the logs of POSIX machines already live there.
var PrivateDir = privateDir()

func privateDir() string {
	if runtime.GOOS == "windows" {
		return "agent-hook-log"
	}
	return "agent-hooks"
}

// Dir is the sink's own directory under an absolute base.
func Dir(base string) string { return filepath.Join(base, "dotfiles", PrivateDir) }

// LogsDir is where the day files are, under an absolute base.
func LogsDir(base string) string { return filepath.Join(Dir(base), "logs") }

// BaseVariables names what Base reads, for the message of a run that finds
// no base.
func BaseVariables() string {
	if runtime.GOOS == "windows" {
		return "LOCALAPPDATA"
	}
	return "XDG_STATE_HOME or HOME"
}

// Base returns an absolute state directory from lookupEnv (os.LookupEnv in the binary).
// Windows uses LOCALAPPDATA. Unix prefers XDG_STATE_HOME, then HOME/.local/state.
func Base(lookupEnv func(string) (string, bool)) (string, bool) {
	if runtime.GOOS == "windows" {
		path, ok := lookupEnv("LOCALAPPDATA")
		if ok && filepath.IsAbs(path) {
			return path, true
		}
		return "", false
	}
	if path, ok := lookupEnv("XDG_STATE_HOME"); ok && filepath.IsAbs(path) {
		return path, true
	}
	if home, ok := lookupEnv("HOME"); ok && filepath.IsAbs(home) {
		return filepath.Join(home, ".local", "state"), true
	}
	return "", false
}
