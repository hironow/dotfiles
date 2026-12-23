// Command agent-home-refs checks that every file reference in the deployed
// instructions of an agent home resolves: AGENTS.md, CLAUDE.md and the guides
// in docs/agents. Run it after a sync.
//
// Exit 0 means that they all resolve, 1 that some are dead, and 2 that a home
// or an argument cannot be read.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/hironow/dotfiles/tools/agent-home-refs/internal/homerefs"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("agent-home-refs", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: agent-home-refs [AGENT_HOME...]\nRead-only: check the file references of deployed instructions (default: ~/.claude).")
	}
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	user, err := os.UserHomeDir()
	if err != nil {
		fmt.Fprintf(stderr, "agent-home-refs: %v\n", err)
		return 2
	}
	homes := flags.Args()
	if len(homes) == 0 {
		homes = []string{filepath.Join(user, ".claude")}
	}
	var problems []string
	for _, home := range homes {
		files, err := instructions(home, user)
		if err != nil {
			fmt.Fprintf(stderr, "agent-home-refs: %s: %v\n", home, err)
			return 2
		}
		problems = append(problems, homerefs.Problems(home, files)...)
	}
	fmt.Fprint(stdout, homerefs.Report(homes, problems))
	if len(problems) > 0 {
		return 1
	}
	return 0
}

// instructions reads the instruction files of a home and looks up what they
// refer to.
func instructions(home, user string) ([]homerefs.File, error) {
	tree := os.DirFS(home)
	var names []string
	for _, pattern := range []string{"AGENTS.md", "CLAUDE.md", "docs/agents/*.md"} {
		matches, err := fs.Glob(tree, pattern)
		if err != nil {
			return nil, err
		}
		names = append(names, matches...)
	}
	var out []homerefs.File
	for _, name := range names {
		text, err := fs.ReadFile(tree, name)
		if err != nil {
			return nil, err
		}
		out = append(out, homerefs.File{Name: path.Base(name), Text: string(text), Dead: dead(string(text), user)})
	}
	return out, nil
}

func dead(text, user string) []string {
	var out []string
	for _, reference := range homerefs.Required(text, user) {
		if !met(reference) {
			out = append(out, reference.Written)
		}
	}
	return out
}

func met(reference homerefs.Reference) bool {
	info, err := os.Stat(reference.Path)
	if err != nil {
		return reference.MetBy(false, false)
	}
	return reference.MetBy(true, info.IsDir())
}
