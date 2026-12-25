package aitools

import (
	"path"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// GitBashVariable tells Claude Code which bash to run on Windows.
const GitBashVariable = "CLAUDE_CODE_GIT_BASH_PATH"

// GitBash is what decides which Git Bash Claude Code runs on native Windows.
// Claude Code 2.1.285 takes the configured one when it is an existing bash,
// else the default installs of Git, else the bash beside the first git on
// PATH, which a shim of scoop defeats. Without one its Bash tool is off, and
// j-cc fails.
type GitBash struct {
	// Configured is the value of GitBashVariable.
	Configured string
	// Git and Sh are the first of each on PATH.
	Git, Sh string
	// Home is the user's home.
	Home string
	// Existing are the files of Places that are there.
	Existing []string
}

// ConfiguredGitBash is what a Claude Code started from this shell is told.
func ConfiguredGitBash(environment []string, found []ClaudeHome) string {
	if value := homes.Value(environment, GitBashVariable); value != "" {
		return value
	}
	read, _ := settingsOf(found) // an unreadable home is reported on its own
	for _, home := range read {
		if home.folder == ".claude" {
			return homes.Value(home.env, GitBashVariable)
		}
	}
	return ""
}

// windowsPath joins and cleans a path of Windows on every OS.
func windowsPath(parts ...string) string {
	return strings.ReplaceAll(path.Clean(strings.ReplaceAll(strings.Join(parts, "/"), `\`, "/")), "/", `\`)
}

// lookup are the files that Claude Code tries, in its order.
func (g GitBash) lookup() []string {
	var files []string
	name := strings.ToLower(windowsPath(g.Configured))
	name = strings.TrimSuffix(name[strings.LastIndex(name, `\`)+1:], ".exe")
	if name == "bash" || name == "sh" {
		files = append(files, g.Configured)
	}
	files = append(files, `C:\Program Files\Git\bin\bash.exe`, `C:\Program Files (x86)\Git\bin\bash.exe`)
	if g.Git != "" {
		files = append(files, windowsPath(g.Git, "../../bin/bash.exe"))
	}
	return files
}

// candidates are the installs to point Claude Code at: the Git that the sh of
// this shell comes from, then the one of scoop.
func (g GitBash) candidates() []string {
	var files []string
	if g.Sh != "" {
		root := windowsPath(g.Sh, "../..")
		if strings.HasSuffix(strings.ToLower(root), `\usr`) {
			root = windowsPath(root, "..")
		}
		files = append(files, windowsPath(root, "bin/bash.exe"))
	}
	return append(files, windowsPath(g.Home, "scoop/apps/git/current/bin/bash.exe"))
}

// Places are the files to look for.
func (g GitBash) Places() []string { return append(g.lookup(), g.candidates()...) }

func (g GitBash) first(files []string) string {
	for _, file := range files {
		if slices.Contains(g.Existing, file) {
			return file
		}
	}
	return ""
}

// ToSet is what harden-env writes for the User: nothing while a value is set
// there, even a wrong one, which a person chose, and nothing while Claude
// Code finds a bash by itself.
func (g GitBash) ToSet(user string) string {
	if user != "" || g.first(g.lookup()) != "" {
		return ""
	}
	return g.first(g.candidates())
}

func (f Facts) claudeGitBash() []machine.Finding {
	const name = "claude-git-bash"
	if f.Host.OS != machine.Windows {
		return nil
	}
	found, candidate := f.GitBash.first(f.GitBash.lookup()), f.GitBash.first(f.GitBash.candidates())
	switch configured := f.GitBash.Configured; {
	case found == "" && candidate == "":
		return one(report.Warn, name, "Claude Code finds no Git Bash, so its Bash tool is off and j-cc fails: "+
			"install Git for Windows, or set "+GitBashVariable+` to its bin\bash.exe`)
	case found == "":
		return one(report.Warn, name, "Claude Code finds no Git Bash, so its Bash tool is off and j-cc fails: "+
			"just harden-env (sets "+GitBashVariable+"="+candidate+" for the User)")
	case configured != "" && configured != found:
		return one(report.Warn, name, GitBashVariable+"="+configured+
			" is not an existing bash, so Claude Code falls back to "+found+": fix or unset it")
	}
	return one(report.OK, name, "Claude Code runs "+found)
}
