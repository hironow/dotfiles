// Command homesync gives the agents' homes their hooks: it plans each home,
// switches its stable link, registration and uninstall mark together, and
// collects the releases that nothing names any more. scripts/sync_agents.py
// starts it, and talks to it in JSON lines (session.go).
//
// It builds a release from the module in its working directory.
package main

import (
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registration"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/releasestore"
)

const usage = "usage: homesync hooks session < JSON lines"

func main() { os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr)) }

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if !slices.Equal(args, []string{"hooks", "session"}) {
		_, _ = fmt.Fprintln(stderr, usage)
		return 64
	}
	store, err := releasestore.Open(stderr)
	if err == nil {
		err = machine{releases: store, disk: releasestore.Disk{}, shell: codexShell{}, render: registration.Main}.serve(stdin, stdout)
	}
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "homesync:", err)
		return 1
	}
	return 0
}
