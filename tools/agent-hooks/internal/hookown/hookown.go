// Package hookown says whose a hook group is. A sync replaces only its own
// groups, so a group it cannot tell to be its own is its user's.
package hookown

import (
	"regexp"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/binarypath"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
)

// Harness is the program that reads a home's registration.
type Harness string

const (
	Claude Harness = "claude"
	Codex  Harness = "codex"
)

// Owner is whose a group is.
type Owner string

const (
	// Person is a group of the home's user, or of another installer.
	Person Owner = "person"
	// Scripts is a group whose every handler runs a script in the home's hooks/.
	Scripts Owner = "scripts"
	// AgentHook is a group whose every handler runs agent-hook through a stable link.
	AgentHook Owner = "agent-hook"
	// Mixed is a group whose every handler is one of the two above, and both occur.
	Mixed Owner = "mixed"
	// Retired is a group of rtk's own hook, which agent-hook's replaces.
	Retired Owner = "retired"
)

// Home is what decides whose a group in its registration is.
type Home struct {
	Harness Harness
	// Directory is the home's directory, written with slashes.
	Directory string
	// ThirdParty are the files in hooks/ that another installer owns, by
	// their path below hooks/, written with slashes.
	ThirdParty []string
}

// OwnerOf is whose the group is. A group with no handler is nobody's, and
// counts as the user's.
func (h Home) OwnerOf(group registrationfile.Group) Owner {
	if len(group.Handlers) == 0 {
		return Person
	}
	if !slices.ContainsFunc(group.Handlers, func(handler registrationfile.Handler) bool {
		return !retired().MatchString(strings.TrimSpace(handler.Command))
	}) {
		return Retired
	}
	var binary, script int
	for _, handler := range group.Handlers {
		switch {
		case !h.writes(handler):
			return Person
		case h.runsAgentHook(handler):
			binary++
		case h.runsScript(handler):
			script++
		default:
			return Person
		}
	}
	switch len(group.Handlers) {
	case binary:
		return AgentHook
	case script:
		return Scripts
	default:
		return Mixed
	}
}

// retired is rtk's own hook, `rtk hook claude` or `rtk hook codex`, also as
// a later rtk may write it: by name or by a quoted path, with or without
// .exe, and with arguments of its own. A wrapper around it is its user's.
func retired() *regexp.Regexp {
	return regexp.MustCompile(`^(?:"[^"]*[/\\])?rtk(?:\.exe)?"?\s+hook\s+(?:claude|codex)(?:\s|$)`)
}

// members are the names a handler may hold, as the renderer writes them. Any
// other member makes the handler its author's: Codex's commandWindows changes
// what runs, and async changes when.
func (h Home) members() []string {
	if h.Harness == Claude {
		return []string{"type", "command", "args", "timeout", "onFailure"}
	}
	return []string{"type", "command", "timeout"}
}

func (h Home) writes(handler registrationfile.Handler) bool {
	return handler.Type == "command" && !slices.ContainsFunc(handler.Members, func(name string) bool {
		return !slices.Contains(h.members(), name)
	})
}

// runsAgentHook reports whether the handler runs agent-hook through a
// home's stable link, placed and quoted as the renderer writes it. What
// follows the program does not count, so the handlers of an older template
// are owned too.
func (h Home) runsAgentHook(handler registrationfile.Handler) bool {
	stable := []string{"stable"}
	if h.Harness == Claude {
		// Exec form: the command is the path itself, and args are apart.
		return handler.HasArgs && binarypath.Check(handler.Command, osOf(handler.Command), "exec", stable) == nil
	}
	for _, form := range launchers() {
		if found := form.start.FindStringSubmatch(handler.Command); found != nil {
			path := strings.ReplaceAll(found[1], form.escaped, "'")
			return binarypath.Check(path, form.os, form.shell, stable) == nil
		}
	}
	return false
}

func osOf(path string) string {
	if binarypath.OnDrive(path) {
		return "windows"
	}
	return "linux"
}

// launcher is one shell form of the renderer.
type launcher struct {
	os, shell string
	start     *regexp.Regexp
	escaped   string // how ' is written inside the quotes
}

// launchers are the renderer's: the program quoted at the start of the
// command, then one space or the end. Shells split words only at a space, a
// tab and a newline, so any other character after the quote (U+3000) is a
// part of the program's name.
func launchers() []launcher {
	return []launcher{
		{"linux", "sh", regexp.MustCompile(`^'((?:[^']|'\\'')*)'(?: |$)`), `'\''`},
		{"windows", "powershell", regexp.MustCompile(`^& '((?:[^']|'')*)'(?: |$)`), "''"},
		{"windows", "cmd", regexp.MustCompile(`^"([^"]*)"(?: |$)`), "'"},
	}
}

// runsScript reports whether the handler runs a file in the home's hooks/
// that is not another installer's.
func (h Home) runsScript(handler registrationfile.Handler) bool {
	// An older sync wrote Windows paths with backslashes.
	before, after, found := strings.Cut(strings.ReplaceAll(handler.Command, `\`, "/"), h.Directory+"/hooks/")
	if !found {
		return false
	}
	// A name that no quote surrounds ends at a space.
	name := regexp.MustCompile(`^[^"\s]+`).FindString(after)
	if quote := lastByte(before); quote == `"` || quote == "'" {
		name, _, _ = strings.Cut(after, quote)
	}
	return !slices.Contains(h.ThirdParty, name)
}

func lastByte(text string) string {
	if text == "" {
		return ""
	}
	return text[len(text)-1:]
}
