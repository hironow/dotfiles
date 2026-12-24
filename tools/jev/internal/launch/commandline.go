package launch

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Verb is one thing the jev command can be asked to do.
type Verb string

// What the jev command can be asked to do.
const (
	VerbLaunch    Verb = "launch"
	VerbHook      Verb = "hook"
	VerbCodexExec Verb = "codex-exec"
	VerbHeadroom  Verb = "headroom"
	VerbVerify    Verb = "verify"
	VerbPi        Verb = "pi"
	VerbFacts     Verb = "facts"
	VerbHelp      Verb = "help"
)

// Overview is what the jev command prints about itself.
const Overview = `usage: jev <command> [...]

  launch claude|pi [...]     start a routed session
  hook agent                 answer Claude Code's PreToolUse hook
  codex-exec [--sandbox ...] run a Codex worker, prompt on stdin
  headroom dashboard         open the dashboard of the recorded proxy
  verify claude|pi|headroom  check a live run end to end
  pi install [--egm-only]    put the Pi home in order
  pi verify-egm <dir>        check an installed EGM bundle
  pi egm-release --json      the EGM tag and commit in force
  pi egm-required-paths      the files an EGM bundle must hold
  pi refresh-rtk             re-vendor rtk's Pi extension
  facts --json --source <dir>  what the doctor asks about this machine, and
                             whether this build matches the source in <dir>`

// ReadCommand reads the jev command line: what to do, and the arguments that
// are left for it. The error is what to show the person who typed it.
func ReadCommand(argv []string) (Verb, []string, error) {
	if len(argv) == 0 {
		return "", nil, errors.New(Overview)
	}
	verb, rest := Verb(argv[0]), argv[1:]
	switch verb {
	case VerbLaunch, VerbCodexExec, VerbVerify, VerbPi, VerbHelp:
		return verb, rest, nil
	case "--help", "-h":
		return VerbHelp, rest, nil
	case VerbHook:
		return only(verb, rest, "agent")
	case VerbHeadroom:
		return only(verb, rest, "dashboard")
	case VerbFacts:
		if len(rest) != 3 || rest[0] != "--json" || rest[1] != "--source" {
			return "", nil, errors.New("usage: jev facts --json --source <dir>")
		}
		return verb, rest[2:], nil
	default:
		return "", nil, fmt.Errorf("jev: unknown command %q\n%s", argv[0], Overview)
	}
}

// only accepts a command that has a single argument it can be given.
func only(verb Verb, rest []string, argument string) (Verb, []string, error) {
	if !slices.Equal(rest, []string{argument}) {
		return "", nil, fmt.Errorf("usage: jev %s %s", verb, argument)
	}
	return verb, nil, nil
}

// ShellQuoted is one word for a POSIX shell.
func ShellQuoted(word string) string {
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}
