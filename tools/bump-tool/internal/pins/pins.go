// Package pins moves the exact ruff or ty pin in the text of every file that
// declares it.
package pins

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// Declaration is a file that pins both tools.
type Declaration struct{ Path, Label string }

const miseConfig = "config/mise/config.toml"

// Declarations are all the files that must hold the same pin.
func Declarations() []Declaration {
	return []Declaration{
		{"pyproject.toml", "root lint group"},
		{"emulator/pyproject.toml", "emulator lint group"},
		{"tools/rttm/pyproject.toml", "RTTM lint group"},
		{miseConfig, "mise config"},
	}
}

// Bump is an accepted request: one of the two tools, and an exact version.
type Bump struct{ tool, version string }

// Parse refuses another tool and anything that is not an exact version.
func Parse(tool, version string) (Bump, error) {
	if !slices.Contains([]string{"ruff", "ty"}, tool) {
		return Bump{}, fmt.Errorf("tool must be ruff or ty, not %q", tool)
	}
	if !regexp.MustCompile(`^[0-9]+(\.[0-9]+)*([a-zA-Z]+[0-9]*)?$`).MatchString(version) {
		return Bump{}, fmt.Errorf("not an exact version: %q", version)
	}
	return Bump{tool, version}, nil
}

// Source is a declaration as it was read. Unreadable says why there is no text.
type Source struct {
	Declaration
	Text, Unreadable string
}

// Options turn off parts of a bump.
type Options struct{ NoLock, DryRun bool }

// File is a path below the checkout and the text it gets.
type File struct{ Path, Text string }

// Lock is a uv project below the checkout and the uv arguments that lock it.
type Lock struct {
	Project string
	Args    []string
}

// Step is one line of the report with the work behind it: a file to write, a
// project to lock, or neither.
type Step struct {
	Line  string
	Write *File
	Lock  *Lock
}

// Plan is every step of the bump in order, or every problem and no step.
func (b Bump) Plan(sources []Source, opts Options) ([]Step, []string) {
	steps, problems := b.edits(sources, opts)
	if len(problems) > 0 {
		return nil, problems
	}
	if !opts.NoLock {
		steps = append(steps, b.locks(opts)...)
	}
	return append(steps, Step{Line: fmt.Sprintf(`
next: hironow/skills pins the same tools in its own lint group --
  (cd <skills clone> && uv add --group lint '%s==%s' && just check)
then: just check`, b.tool, b.version)}), nil
}

func (b Bump) edits(sources []Source, opts Options) ([]Step, []string) {
	const exact = `[0-9][0-9A-Za-z.]*`
	inGroup := regexp.MustCompile(`"` + b.tool + `==` + exact + `"`)
	inMise := regexp.MustCompile(`(?m)^` + b.tool + ` = "` + exact + `"(\r?)$`)
	var steps []Step
	var problems []string
	for _, src := range sources {
		pin, moved := inGroup, `"`+b.tool+`==`+b.version+`"`
		if src.Path == miseConfig {
			pin, moved = inMise, b.tool+` = "`+b.version+`"$1`
		}
		sites := len(pin.FindAllString(src.Text, -1))
		switch {
		case src.Unreadable != "":
			problems = append(problems, fmt.Sprintf("%s: cannot read (%s)", src.Path, src.Unreadable))
		case sites == 0:
			problems = append(problems, fmt.Sprintf("%s: no exact %s pin found (%s)", src.Path, b.tool, src.Label))
		default:
			step := Step{Line: "would set "}
			if !opts.DryRun {
				step = Step{Line: "set ", Write: &File{src.Path, pin.ReplaceAllString(src.Text, moved)}}
			}
			step.Line += fmt.Sprintf("%s: %s -> %s %s (sites: %d)", src.Label, src.Path, b.tool, b.version, sites)
			steps = append(steps, step)
		}
	}
	return steps, problems
}

func (b Bump) locks(opts Options) []Step {
	var steps []Step
	for _, project := range []string{".", "emulator", "tools/rttm"} {
		lock := &Lock{project, []string{"lock", "--upgrade-package", b.tool}}
		step := Step{Line: fmt.Sprintf("$ (cd %s && uv %s)", project, strings.Join(lock.Args, " "))}
		if !opts.DryRun {
			step.Lock = lock
		}
		steps = append(steps, step)
	}
	return steps
}
