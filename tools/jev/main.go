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

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
)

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
	verb, rest, err := launch.ReadCommand(argv)
	if err != nil {
		w.tell(err.Error())
		return 2
	}
	switch verb {
	case launch.VerbLaunch:
		return w.runLaunch(rest)
	case launch.VerbHook:
		return w.runHook(stdin)
	case launch.VerbCodexExec:
		return w.runCodexExec(rest, stdin)
	case launch.VerbHeadroom:
		return w.dashboard()
	case launch.VerbFacts:
		return w.runFacts(rest[0])
	case launch.VerbPi:
		return w.runPi(rest)
	case launch.VerbVerify:
		return w.runVerify(rest)
	case launch.VerbHelp:
		fmt.Fprintln(w.Out, launch.Overview)
	}
	return 0
}

// tell says something to the person at the terminal, one line each.
func (w World) tell(lines ...string) {
	for _, line := range lines {
		fmt.Fprintln(w.Err, line)
	}
}

// environMap reads this process's environment as values.
func environMap(environ []string) map[string]string {
	env := make(map[string]string, len(environ))
	for _, entry := range environ {
		name, value, _ := strings.Cut(entry, "=")
		env[name] = value
	}
	return env
}
