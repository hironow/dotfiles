package releasestore

import (
	"os"
	"path/filepath"
)

// dataRoot holds the releases and each home's link: XDG_DATA_HOME, or
// .local/share in the user's own directory. It is not LOCALAPPDATA on Windows,
// for the reason logsink.Base gives: a release that a session in a packaged
// app built there would be missing for every other program.
func dataRoot() (string, error) {
	if root := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(root) {
		return filepath.Join(root, "dotfiles", "agent-hooks"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".local", "share", "dotfiles", "agent-hooks"), nil
}
