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

// Executable is a command found on PATH.
type Executable struct {
	Name string
	Path string
	// Target is where the path leads after every link, with forward slashes.
	Target string
}

// Facts is what the shell read on this machine. A tool that is not on it has
// nothing installed, but for uv: what it installed stays when it goes.
type Facts struct {
	Executables []Executable
	// Uv is the answer of `uv tool dir`, and UvTools the folders in there.
	Uv      machine.Answer
	UvTools []string
	// Brew is the answer of `brew list --formula`.
	Brew machine.Answer
	// Mise is the answer of `mise ls --json`.
	Mise machine.Answer
	// VSCode is the answer of `code --list-extensions`.
	VSCode machine.Answer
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

// Remarks are what a prune says beside the artefacts: what it could not look
// at, and that there is nothing to do.
func (f Found) Remarks() []string {
	var remarks []string
	for _, problem := range f.Unanswered {
		remarks = append(remarks, "not looked at: "+problem)
	}
	switch {
	case len(f.Artefacts) > 0:
	case len(f.Unanswered) > 0:
		remarks = append(remarks, "no retired Python tool was found elsewhere")
	default:
		remarks = append(remarks, "no retired Python tool was found")
	}
	return remarks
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
	answered := func(tool string, answer machine.Answer) bool {
		if answer.Found && !answer.Worked() {
			found.Unanswered = append(found.Unanswered, tool+": "+answer.Failure())
		}
		return answer.Worked()
	}
	if !facts.Uv.Found {
		found.Unanswered = append(found.Unanswered, "uv: it is not on PATH, and what it installed may still be here")
	}
	if answered("uv", facts.Uv) {
		add(uvTool, among(facts.UvTools, "mypy", "ruff", "pyright")...)
	}
	if answered("brew", facts.Brew) {
		add(brewFormula, among(strings.Fields(facts.Brew.Stdout), "ruff", "pyright")...)
	}
	if answered("mise", facts.Mise) {
		versions, err := unmanaged(facts.Mise.Stdout, "ruff", "ty")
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
		add(extension, among(strings.Fields(facts.VSCode.Stdout), "ms-python.mypy-type-checker")...)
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
// all, and then Remark says why.
type Removal struct {
	Command []string
	Paths   []string
	Remark  string
}

// Removal takes a copy away with what brought it. An executable may be gone
// by now, with the tool that brought it: there says whether it is still at
// its path. Of the executables only the global pyright of npm is removed here
// (<prefix>/lib/node_modules/pyright); that of a project belongs to the
// project, and the inside of a Homebrew formula to Homebrew.
func (a Artefact) Removal(there bool) Removal {
	switch a.Kind {
	case uvTool:
		return Removal{Command: []string{"uv", "tool", "uninstall", a.Name}}
	case brewFormula:
		return Removal{Command: []string{"brew", "uninstall", a.Name}}
	case miseVersion:
		return Removal{Command: []string{"mise", "uninstall", a.Name}}
	case extension:
		return a.left("an extension of the editor -- uninstall it in VS Code")
	}
	const global = "/lib/node_modules/pyright"
	prefix, _, isGlobal := strings.Cut(a.Target, global+"/")
	inFormula := strings.Contains(prefix, "/Cellar/")
	switch {
	case isGlobal && !inFormula:
		return Removal{Paths: []string{prefix + global, a.Path}}
	case there && inFormula:
		return a.left("it is inside a Homebrew formula -- uninstall that with brew")
	case there:
		return a.left("nothing here knows what brought it -- remove it by hand")
	default:
		return Removal{Remark: "gone " + a.String()}
	}
}

func (a Artefact) left(why string) Removal {
	return Removal{Remark: "left " + a.String() + " (" + why + ")"}
}
