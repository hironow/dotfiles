// Command jev routes a Claude Code or Pi session through Jev: it asks Jev how
// hard the task is, picks a model and an effort, readies a headroom proxy, and
// starts the host. It also answers the worker hook, runs a Codex worker, puts
// the Pi home in order, and checks that all of it really happened.
package main

import (
	"fmt"
	"io"
	"os"
	"strings"
)

const usage = `usage: jev <command> [...]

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
  facts --json               what the doctor asks about this machine`

func main() {
	world, err := realWorld()
	if err != nil {
		fmt.Fprintf(os.Stderr, "jev: %v\n", err)
		os.Exit(1)
	}
	os.Exit(world.run(os.Args[1:], os.Stdin))
}

// run dispatches one command. Every command returns an exit code; none of them
// stops the process on its own.
func (w World) run(argv []string, stdin io.Reader) int {
	if len(argv) == 0 {
		fmt.Fprintln(w.Err, usage)
		return 2
	}
	rest := argv[1:]
	switch argv[0] {
	case "launch":
		return w.runLaunch(rest)
	case "hook":
		if len(rest) != 1 || rest[0] != "agent" {
			fmt.Fprintln(w.Err, "usage: jev hook agent")
			return 2
		}
		return w.runHook(stdin)
	case "codex-exec":
		return w.runCodexExec(rest, stdin)
	case "headroom":
		if len(rest) != 1 || rest[0] != "dashboard" {
			fmt.Fprintln(w.Err, "usage: jev headroom dashboard")
			return 2
		}
		return w.dashboard()
	case "facts":
		return w.runFacts(rest)
	case "pi":
		return w.runPi(rest)
	case "verify":
		return w.runVerify(rest)
	case "help", "--help", "-h":
		fmt.Fprintln(w.Out, usage)
		return 0
	}
	fmt.Fprintf(w.Err, "jev: unknown command %q\n%s\n", argv[0], usage)
	return 2
}

// environMap reads this process's environment as values.
func environMap(environ []string) map[string]string {
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		name, value, found := strings.Cut(entry, "=")
		if found {
			env[name] = value
		}
	}
	return env
}
