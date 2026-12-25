// Package pythonretired finds the Python tools that ADR-0044 retired: mypy and
// pyright, and the copies of ruff and ty that mise does not keep.
//
// The package is pure: values in, values out.
package pythonretired

import (
	"slices"
	"strings"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

// Answer is what one tool said about what it has installed.
type Answer struct {
	// Asked is false for a tool that is not on this machine: it has nothing.
	Asked bool
	Text  string
	// Problem says why there is no answer.
	Problem string
}

// Executable is a command found on PATH.
type Executable struct {
	Name string
	Path string
	// Target is where the path leads after every link, with forward slashes.
	Target string
}

// Facts is what the shell read on this machine.
type Facts struct {
	Executables []Executable
	// Uv is the answer of `uv tool dir`, and UvTools the folders in there.
	Uv      Answer
	UvTools []string
	// Brew is the answer of `brew list --formula`.
	Brew Answer
	// Mise is the answer of `mise ls --json`.
	Mise Answer
	// VSCode is the answer of `code --list-extensions`.
	VSCode Answer
}

// Executables are the commands to look for on PATH.
func Executables() []string {
	return []string{"mypy", "dmypy", "pyright", "pyright-langserver"}
}

// Kind says what brought a copy.
type Kind string

const (
	uvTool      Kind = "uv-tool"
	brewFormula Kind = "brew"
	miseVersion Kind = "mise-unmanaged"
	executable  Kind = "path"
	extension   Kind = "vscode"
)

// Artefact is one retired copy.
type Artefact struct {
	Kind Kind
	Name string
	// Path and Target are those of an executable.
	Path   string
	Target string
}

func (a Artefact) String() string {
	text := string(a.Kind) + ":" + a.Name
	if a.Path != "" {
		text += ":" + a.Path
	}
	return text
}

// Found is what is on this machine, and what could not be looked at.
type Found struct {
	Artefacts  []Artefact
	Unanswered []string
}

// Sweep is what doctor reports.
func (f Found) Sweep() machine.Sweep {
	sweep := machine.Sweep{Unanswered: f.Unanswered}
	for _, artefact := range f.Artefacts {
		sweep.Findings = append(sweep.Findings, artefact.String())
	}
	return sweep
}

// Find lists the retired copies. The executables come after the tools that
// may have brought them, so that a prune sees which ones went away with those.
func Find(facts Facts) Found {
	var found Found
	add := func(kind Kind, names ...string) {
		for _, name := range names {
			found.Artefacts = append(found.Artefacts, Artefact{Kind: kind, Name: name})
		}
	}
	// answered says whether a tool's answer can be read. A tool that failed
	// proves nothing about what it has.
	answered := func(tool string, answer Answer) bool {
		if answer.Problem != "" {
			found.Unanswered = append(found.Unanswered, tool+": "+answer.Problem)
		}
		return answer.Asked && answer.Problem == ""
	}
	if answered("uv", facts.Uv) {
		add(uvTool, among(facts.UvTools, "mypy", "ruff", "pyright")...)
	}
	if answered("brew", facts.Brew) {
		add(brewFormula, among(strings.Fields(facts.Brew.Text), "ruff", "pyright")...)
	}
	if answered("mise", facts.Mise) {
		versions, err := unmanaged(facts.Mise.Text, "ruff", "ty")
		if err != nil {
			found.Unanswered = append(found.Unanswered, "mise: "+err.Error())
		}
		add(miseVersion, versions...)
	}
	for _, command := range facts.Executables {
		found.Artefacts = append(found.Artefacts,
			Artefact{Kind: executable, Name: command.Name, Path: command.Path, Target: command.Target})
	}
	if answered("code", facts.VSCode) {
		add(extension, among(strings.Fields(facts.VSCode.Text), "ms-python.mypy-type-checker")...)
	}
	return found
}

func among(installed []string, retired ...string) []string {
	var both []string
	for _, name := range retired {
		if slices.Contains(installed, name) {
			both = append(both, name)
		}
	}
	return both
}

// unmanaged lists the installed versions that no config asks for: mise names
// the source of every other one.
func unmanaged(list string, tools ...string) ([]string, error) {
	var installed map[string][]struct {
		Version   string           `json:"version"`
		Installed bool             `json:"installed"`
		Source    *json.RawMessage `json:"source"`
	}
	if err := json.Unmarshal([]byte(list), &installed); err != nil {
		return nil, err
	}
	var versions []string
	for _, tool := range tools {
		for _, version := range installed[tool] {
			if version.Installed && version.Source == nil {
				versions = append(versions, tool+"@"+version.Version)
			}
		}
	}
	return versions, nil
}

// Removal is how a copy goes away: by a command, by removing paths, or not at
// all, and then Left says why.
type Removal struct {
	Command []string
	Paths   []string
	Left    string
}

// Removal takes a copy away with what brought it. Of the executables only the
// global pyright of npm is removed here (<prefix>/lib/node_modules/pyright);
// that of a project belongs to the project.
func (a Artefact) Removal() Removal {
	switch a.Kind {
	case uvTool:
		return Removal{Command: []string{"uv", "tool", "uninstall", a.Name}}
	case brewFormula:
		return Removal{Command: []string{"brew", "uninstall", a.Name}}
	case miseVersion:
		return Removal{Command: []string{"mise", "uninstall", a.Name}}
	case extension:
		return Removal{Left: "an extension of the editor -- uninstall it in VS Code"}
	}
	const global = "/lib/node_modules/pyright"
	prefix, _, isGlobal := strings.Cut(a.Target, global+"/")
	if !isGlobal {
		return Removal{Left: "nothing here knows what brought it -- remove it by hand"}
	}
	return Removal{Paths: []string{prefix + global, a.Path}}
}
