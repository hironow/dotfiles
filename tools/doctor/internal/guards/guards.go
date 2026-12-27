// Package guards asks the guards that the agent homes register whether they
// hold. Reading a registration shows what an agent would start; only starting
// it shows that it starts on this machine and blocks what it must.
//
// A guard of agent-hook is started exactly as registered, once with an input
// it must block and once with one it must let through. The second question
// finds a guard that is broken: every launcher turns a failure into a block.
//
// The package is pure: values in, values out.
package guards

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

// Name is what the lines of this check are named.
const Name = "agent-guards"

// names are the guards of agent-hook, as `--hook` takes them.
func names() []string { return []string{"command-guard", "files-guard", "secrets-guard"} }

// tools are those before which agent-hook's renderer registers a guard.
func tools(guard string) string {
	if guard == "command-guard" {
		return "Bash"
	}
	return "Write|Edit|NotebookEdit"
}

// Home is one agent home of this machine and the file with its hooks.
type Home struct {
	// Name is how the home is named to the operator.
	Name string
	// Kind is homes.Claude or homes.Codex.
	Kind string
	// Registration is the file, or nothing when it is not there.
	Registration []byte
	// Problem says why the file could not be read.
	Problem string
}

// Shell is the program that runs the hooks of Codex on this machine, or
// nothing where there is none.
type Shell struct {
	Program    string
	PowerShell bool
}

// CodexShell picks it: PowerShell on Windows, and elsewhere the person's own,
// whose startup files can spoil an answer. One that cannot read the launcher
// gets the plain sh in its place.
func CodexShell(host machine.Host, own, sh, powerShell string) Shell {
	switch {
	case host.OS == machine.Windows:
		return Shell{Program: powerShell, PowerShell: true}
	case slices.Contains([]string{"zsh", "bash", "sh", "dash", "ksh"}, path.Base(own)):
		return Shell{Program: own}
	default:
		return Shell{Program: sh}
	}
}

// Guard is one registered guard and how its agent starts it.
type Guard struct {
	Name string
	// Home is the name of the home that registers it.
	Home    string
	Program string
	Args    []string
	kind    string
}

// Plan is what this check does on this machine.
type Plan struct {
	Guards []Guard
	// Problems are the registrations that are not started, and why.
	Problems []string
}

// handler is one hook of a registration.
type handler struct {
	Type    string `json:"type"`
	Command string `json:"command"`
	Args    any    `json:"args"`
	// tools are those of the group that the hook stands in.
	tools string
}

// Read finds the guards of agent-hook in these homes. Only a form that
// agent-hook's own renderer writes is started: anything else in the file is
// somebody else's command.
func Read(found []Home, shell Shell) Plan {
	var plan Plan
	for _, home := range found {
		handlers, err := home.handlers()
		if err != nil {
			plan.Problems = append(plan.Problems, fmt.Sprintf("cannot read the hooks of %s: %v", home.Name, err))
			continue
		}
		for _, handler := range handlers {
			name := handler.guard()
			if name == "" {
				continue
			}
			guard := Guard{Name: name, Home: home.Name, kind: home.Kind}
			var why string
			if guard.Program, guard.Args, why = handler.start(home.Kind, name, shell); why != "" {
				plan.Problems = append(plan.Problems, fmt.Sprintf("%s of %s was not started: %s", name, home.Name, why))
				continue
			}
			plan.Guards = append(plan.Guards, guard)
		}
	}
	return plan
}

func (h Home) handlers() ([]handler, error) {
	if h.Problem != "" {
		return nil, fmt.Errorf("%s", h.Problem)
	}
	if h.Registration == nil {
		return nil, nil
	}
	var file struct {
		Hooks struct {
			Before []struct {
				Matcher string    `json:"matcher"`
				Hooks   []handler `json:"hooks"`
			} `json:"PreToolUse"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(h.Registration, &file); err != nil {
		return nil, err
	}
	var handlers []handler
	for _, group := range file.Hooks.Before {
		for _, hook := range group.Hooks {
			hook.tools = group.Matcher
			handlers = append(handlers, hook)
		}
	}
	return handlers, nil
}

func (h handler) words() []string {
	args, _ := h.Args.([]any)
	var words []string
	for _, arg := range args {
		words = append(words, fmt.Sprint(arg))
	}
	return words
}

// guard is the guard of agent-hook that a handler names, in whatever form.
func (h handler) guard() string {
	line := strings.Join(append([]string{h.Command}, h.words()...), " ")
	for _, name := range names() {
		if strings.Contains(line, "agent-hook") && strings.Contains(line, "--hook "+name) {
			return name
		}
	}
	return ""
}

// start is how the agent starts this handler, or why this check does not.
func (h handler) start(kind, name string, shell Shell) (program string, args []string, why string) {
	const unknown = "it is registered in a form that this check does not know on this system"
	if h.tools != tools(name) {
		return "", nil, fmt.Sprintf("it is registered for the tools %q, not for %q", h.tools, tools(name))
	}
	if h.Type != "command" {
		return "", nil, unknown
	}
	if kind == homes.Claude {
		words := []string{"claude", "pre", "--hook", name}
		if !isLink(h.Command) || !slices.Equal(h.words(), words) {
			return "", nil, unknown
		}
		return h.Command, words, ""
	}
	form, words := posixForm(name), []string{"-c", h.Command}
	if shell.PowerShell {
		form, words = powerShellForm(name), []string{"-NoProfile", "-Command", h.Command}
	}
	if !form.fits(h.Command) {
		return "", nil, unknown
	}
	if shell.Program == "" {
		return "", nil, "this machine has no shell for it"
	}
	return shell.Program, words, ""
}

// form is one line of shell that starts agent-hook: a quoted path between a
// head and a tail that never change.
type form struct {
	head, tail string
	// escaped is how a quote is written inside the quotes.
	escaped string
	// special are the characters that mean more than themselves in there.
	special string
}

func posixForm(name string) form {
	return form{
		head:    "'",
		tail:    "' codex pre --hook " + name + ` || { printf '%s\n' '` + launcherFailed + `' >&2; exit 2; }`,
		escaped: `'\''`,
		special: "'",
	}
}

func powerShellForm(name string) form {
	return form{
		head: "& '",
		tail: "' codex pre --hook " + name + `; if ($LASTEXITCODE -ne 0) { '{"hookSpecificOutput":{"hookEventName":"PreToolUse",` +
			`"permissionDecision":"deny","permissionDecisionReason":"` + launcherFailed + `"}}' }`,
		escaped: "''",
		// PowerShell ends a quoted string at a curly quote too, and `&` looks
		// for files that fit a wildcard.
		special: "'\u2018\u2019\u201a\u201b*?[]",
	}
}

// launcherFailed is what a launcher says when agent-hook itself failed.
const launcherFailed = "agent-hook failed"

func (f form) fits(command string) bool {
	rest, headed := strings.CutPrefix(command, f.head)
	quoted, tailed := strings.CutSuffix(rest, f.tail)
	if !headed || !tailed || strings.ContainsAny(strings.ReplaceAll(quoted, f.escaped, ""), f.special) {
		return false
	}
	return isLink(strings.ReplaceAll(quoted, f.escaped, "'"))
}

// isLink says whether a path is the stable link of a home to agent-hook.
func isLink(program string) bool {
	tidy := strings.ReplaceAll(program, `\`, "/")
	link := strings.TrimSuffix(path.Base(tidy), ".exe")
	return link == "agent-hook" && strings.HasSuffix(path.Dir(path.Dir(tidy)), "/dotfiles/agent-hooks/current")
}
