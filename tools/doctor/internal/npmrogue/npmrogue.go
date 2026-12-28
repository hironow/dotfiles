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
	"cmp"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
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
func NodeInstalls(where machine.Answer) (string, error) {
	if !where.Worked() {
		return "", errors.New("mise where node: " + where.Failure())
	}
	version := strings.ReplaceAll(strings.TrimSpace(where.Stdout), `\`, "/")
	installs := path.Dir(version)
	if !strings.HasSuffix(installs, "/installs/node") {
		return "", fmt.Errorf("`mise where node` answered %q, which is no node version of mise", version)
	}
	return installs, nil
}

// Node is a name in the folder of the node versions, and the folder it leads
// to, or nothing when that cannot be followed.
type Node struct {
	Name   string
	Folder string
}

// Versions leaves out the other names of a node version: mise links `24` and
// `latest` to `24.1.0`. A version goes by the name of its own folder, and one
// that is linked from elsewhere by its first name.
func Versions(nodes []Node) []string {
	names := map[string]string{}
	for _, node := range nodes {
		folder := cmp.Or(node.Folder, node.Name)
		if _, known := names[folder]; !known || node.Name == path.Base(folder) {
			names[folder] = node.Name
		}
	}
	return slices.Sorted(maps.Values(names))
}

// Places are the folders of every copy that could be there, below the folder
// of the node versions.
func Places(nodes []string) []string {
	var places []string
	for _, candidate := range candidates(nodes) {
		places = append(places, candidate.Folders()...)
	}
	return places
}

// CopiesAt are the copies that have one of these folders.
func CopiesAt(nodes, places []string) []Copy {
	return slices.DeleteFunc(candidates(nodes), func(candidate Copy) bool {
		return !slices.ContainsFunc(candidate.Folders(), func(folder string) bool {
			return slices.Contains(places, folder)
		})
	})
}

func candidates(nodes []string) []Copy {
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

// Part is a name that a copy can have below the folder of the node versions,
// and what the disk answered about it.
type Part struct {
	Name  string
	There bool
	// Unseen is why the disk did not say whether something is there.
	Unseen string
	// Folder is the one that the name is really in, after every link on the
	// way, and Unfollowed why nobody knows it.
	Folder     string
	Unfollowed string
}

func (p Part) real() string { return path.Join(p.Folder, path.Base(p.Name)) }

// Removal is what a prune does with a copy: it takes away these names, which
// have no link on the way, or it leaves the whole copy and says why.
type Removal struct {
	Names  []string
	Remark string
}

// Removal leaves a copy when a part of it is not known, or when a link keeps
// one outside the folder of the node versions: what is there is not mise's.
func (c Copy) Removal(installs string, parts []Part) Removal {
	var names []string
	left := fmt.Sprintf("left %s in node %s and removed nothing of it: ", c.Package, c.Node)
	for _, part := range parts {
		switch {
		case part.Unseen != "":
			return Removal{Remark: left + fmt.Sprintf("cannot tell whether %s is there (%s) -- "+
				"give yourself access to it and run this again", part.Name, part.Unseen)}
		case !part.There:
		case part.Folder == "":
			return Removal{Remark: left + fmt.Sprintf("cannot tell where %s really is (%s) -- "+
				"look where its links lead and remove it by hand", part.Name, part.Unfollowed)}
		case !strings.HasPrefix(part.real(), installs+"/"):
			return Removal{Remark: left + fmt.Sprintf("a link leads to %s, which is not mise's -- "+
				"remove it there with what installed it, or take the link away, and run this again", part.real())}
		default:
			names = append(names, part.Direct(installs))
		}
	}
	return Removal{Names: names}
}

// Direct is the name of the part without a link on the way to it. A part that
// is not known to be in the folder keeps its name.
func (p Part) Direct(installs string) string {
	if direct, inside := strings.CutPrefix(p.real(), installs+"/"); inside {
		return direct
	}
	return p.Name
}

// Found is what is below the folder of the node versions, or the reason why
// nobody could look.
type Found struct {
	Installs string
	Copies   []Copy
	Problem  string
}

// Sweep is what doctor reports.
func (f Found) Sweep() machine.Sweep {
	var sweep machine.Sweep
	for _, found := range f.Copies {
		sweep.Findings = append(sweep.Findings, found.String())
	}
	if f.Problem != "" {
		sweep.Unanswered = []string{f.Problem}
	}
	return sweep
}
