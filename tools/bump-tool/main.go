// Command bump-tool moves the exact ruff or ty pin in every file that declares
// it and locks the uv projects again. Dependabot ignores both tools, so a pin
// moves only this way.
//
// Exit 0 means done, 1 that nothing was written or a lock failed, and 2 a wrong
// argument.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/hironow/dotfiles/tools/bump-tool/internal/pins"
)

// projectLocker resolves one uv project's lockfile again.
type projectLocker interface {
	Lock(dir string, args []string) error
}

type uvCLI struct{ stdout, stderr io.Writer }

func (u uvCLI) Lock(dir string, args []string) error {
	cmd := exec.Command("uv", args...)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, u.stdout, u.stderr
	return cmd.Run()
}

func main() {
	os.Exit(run(os.Args[1:], uvCLI{os.Stdout, os.Stderr}, os.Stdout, os.Stderr))
}

func run(args []string, uv projectLocker, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("bump-tool", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() {
		fmt.Fprint(stderr, "usage: bump-tool [flags] ruff|ty VERSION\n\nVERSION is exact, such as 0.15.23.\n\nflags:\n")
		flags.PrintDefaults()
	}
	repo := flags.String("repo", ".", "the checkout to change")
	var opts pins.Options
	flags.BoolVar(&opts.NoLock, "no-lock", false, "leave the uv lockfiles alone")
	flags.BoolVar(&opts.DryRun, "dry-run", false, "print the plan and write nothing")
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	if flags.NArg() != 2 {
		flags.Usage()
		return 2
	}
	bump, err := pins.Parse(flags.Arg(0), flags.Arg(1))
	if err != nil {
		fmt.Fprintf(stderr, "bump-tool: %v\n", err)
		return 2
	}

	steps, problems := bump.Plan(read(*repo), opts)
	if len(problems) > 0 {
		fmt.Fprintf(stderr, "bump-tool: %s\nbump-tool: nothing written\n", strings.Join(problems, "\nbump-tool: "))
		return 1
	}
	for _, step := range steps {
		fmt.Fprintln(stdout, step.Line)
		if step.Write != nil {
			err = os.WriteFile(filepath.Join(*repo, step.Write.Path), []byte(step.Write.Text), 0o600)
		}
		if step.Lock != nil {
			err = uv.Lock(filepath.Join(*repo, step.Lock.Project), step.Lock.Args)
		}
		if err != nil {
			fmt.Fprintf(stderr, "bump-tool: the step above failed: %v\n", err)
			return 1
		}
	}
	return 0
}

// read takes every declaration's text, or the reason why it has none.
func read(repo string) []pins.Source {
	var out []pins.Source
	for _, d := range pins.Declarations() {
		text, err := os.ReadFile(filepath.Join(repo, d.Path))
		src := pins.Source{Declaration: d, Text: string(text)}
		if err != nil {
			src.Unreadable = err.Error()
		}
		out = append(out, src)
	}
	return out
}
