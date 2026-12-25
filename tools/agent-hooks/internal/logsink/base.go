package logsink

import (
	"path/filepath"
	"runtime"
)

// directoryName is the sink's directory under Base/dotfiles. It holds the day
// files and the salt, beside the switch's lock and journals.
const directoryName = "agent-hooks"

// Dir is the sink's own directory under an absolute base.
func Dir(base string) string { return filepath.Join(base, "dotfiles", directoryName) }

// LogsDir is where the day files are, under an absolute base.
func LogsDir(base string) string { return filepath.Join(Dir(base), "logs") }

// homeVariable names the variable that holds the user's own directory.
func homeVariable() string {
	if runtime.GOOS == "windows" {
		return "USERPROFILE"
	}
	return "HOME"
}

// BaseVariables names what Base reads, for the message of a run that finds
// no base.
func BaseVariables() string { return "XDG_STATE_HOME or " + homeVariable() }

// Base returns an absolute state directory from lookupEnv (os.LookupEnv in the
// binary): XDG_STATE_HOME, or .local/state in the user's own directory.
//
// It is not LOCALAPPDATA on Windows. Windows redirects what a packaged app
// makes there to a copy of the app's own. Claude's desktop app is one, so what
// a session in it wrote, no other program would find.
func Base(lookupEnv func(string) (string, bool)) (string, bool) {
	if path, ok := lookupEnv("XDG_STATE_HOME"); ok && filepath.IsAbs(path) {
		return path, true
	}
	if home, ok := lookupEnv(homeVariable()); ok && filepath.IsAbs(home) {
		return filepath.Join(home, ".local", "state"), true
	}
	return "", false
}
