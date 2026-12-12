// commitmarkers checks the pair of breaking-change markers on the commits a PR introduces.
package main

import (
	"agent-baseline/tools/commitmarkers/internal/markers"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

var commitID = regexp.MustCompile(`^(?:[0-9a-f]{40}|[0-9a-f]{64})$`)

func run(dir string, args []string, diagnostics io.Writer) int {
	const usage = "usage: commitmarkers [--root DIR] BASE_COMMIT_ID HEAD_COMMIT_ID\nRead-only: check non-merge commits in BASE..HEAD (default: current checkout)."
	fs := flag.NewFlagSet("commitmarkers", flag.ContinueOnError)
	fs.SetOutput(diagnostics)
	fs.Usage = func() { fmt.Fprintln(diagnostics, usage) }
	root := fs.String("root", dir, "local checkout")
	err := fs.Parse(args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return 2
	}
	dir = *root
	args = fs.Args()
	if dir == "" || len(args) != 2 || !commitID.MatchString(args[0]) || !commitID.MatchString(args[1]) {
		fmt.Fprintln(diagnostics, usage)
		return 2
	}
	git := func(argv ...string) (string, error) {
		cmd := exec.Command("git", argv...) //nolint:gosec // G204: fixed subcommands, validated hex commit IDs, no shell.
		cmd.Dir = dir
		cmd.Stderr = diagnostics
		data, err := cmd.Output()
		return string(data), err
	}
	shallow, err := git("rev-parse", "--is-shallow-repository")
	if err != nil || strings.TrimSpace(shallow) != "false" {
		fmt.Fprintln(diagnostics, "commitmarkers requires complete Git history")
		return 2
	}
	ids, err := git("rev-list", "--no-merges", args[0]+".."+args[1], "--")
	if err != nil {
		return 2
	}
	code := 0
	for _, id := range strings.Fields(ids) {
		msg, err := git("show", "--no-patch", "--no-notes", "--no-show-signature", "--format=%B", id, "--")
		if err != nil {
			return 2
		}
		if !markers.ValidMessage(msg) {
			fmt.Fprintf(diagnostics, "%s: use both a ! header and a nonempty BREAKING CHANGE: footer\n", id)
			code = 1
		}
	}
	return code
}

func main() { os.Exit(run(".", os.Args[1:], os.Stderr)) }
