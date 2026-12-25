// Package npmrogue finds the copies of the AI CLIs that npm put into a node
// version of mise.
//
// mise keeps these CLIs in folders of their own. A stray global install --
// `codex update` runs one -- lands in the node version that is active at that
// moment and wins over mise's copy on PATH, in that node version only.
//
// The package is pure: values in, values out. Every path has forward slashes.
package npmrogue

import (
	"fmt"
	"path"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

// Copy is one CLI in the global packages of one node version.
type Copy struct {
	Node    string
	Package string
	Command string
}

func (c Copy) String() string {
	return c.Node + ":" + c.Package + ":" + c.Command
}

// NodeInstalls is the folder with one folder per node version. It accepts
// only an answer of `mise where node` that has the shape of one: a prune must
// never be sent anywhere else.
func NodeInstalls(where string) (string, error) {
	version := strings.ReplaceAll(strings.TrimSpace(where), `\`, "/")
	installs := path.Dir(version)
	if !strings.HasSuffix(installs, "/installs/node") {
		return "", fmt.Errorf("`mise where node` answered %q, which is no node version of mise", version)
	}
	return installs, nil
}

// Candidates are the copies that could be there.
func Candidates(nodes []string) []Copy {
	var copies []Copy
	for _, node := range nodes {
		copies = append(copies,
			Copy{Node: node, Package: "@openai/codex", Command: "codex"},
			Copy{Node: node, Package: "@anthropic-ai/claude-code", Command: "claude"},
			Copy{Node: node, Package: "@github/copilot", Command: "copilot"},
			Copy{Node: node, Package: "@earendil-works/pi-coding-agent", Command: "pi"},
		)
	}
	return copies
}

// Folders is where npm keeps the package, on Windows and on Unix.
func (c Copy) Folders() []string {
	return []string{
		c.Node + "/node_modules/" + c.Package,
		c.Node + "/lib/node_modules/" + c.Package,
	}
}

// Starters are the files on PATH that start the copy.
func (c Copy) Starters() []string {
	command := c.Node + "/" + c.Command
	return []string{command, command + ".cmd", command + ".ps1", c.Node + "/bin/" + c.Command}
}

// IsLeftover says that a name beside the package is a folder that npm renamed
// and could not clean up.
func (c Copy) IsLeftover(name string) bool {
	return strings.HasPrefix(name, "."+path.Base(c.Package)+"-")
}

// Sweep is what doctor reports: the copies, or why they could not be looked
// for.
func Sweep(copies []Copy, problem string) machine.Sweep {
	var sweep machine.Sweep
	for _, found := range copies {
		sweep.Findings = append(sweep.Findings, found.String())
	}
	if problem != "" {
		sweep.Unanswered = []string{problem}
	}
	return sweep
}
