// consumerpolicy checks an adopting checkout without modifying its index or fetching dependencies.
package main

import (
	"agent-baseline/tools/consumerpolicy/internal/policy"
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
)

func git(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...) //nolint:gosec // G204: fixed git operations and validated object IDs, never shell input.
	cmd.Dir = root
	b, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("git %s: %w", args[0], err)
	}
	return string(b), nil
}

func layout(root string) error {
	out, err := git(root, "ls-files", "--full-name", "-sz")
	if err != nil {
		return err
	}
	return policy.CheckLayout(out)
}

const usage = "usage: consumerpolicy layout [--root DIR]\n       consumerpolicy locks [--root DIR] BASE_COMMIT HEAD_COMMIT\nRead-only: check tracked layout or compare committed uv.lock dependencies."

func run(args []string, out, diag io.Writer) int {
	if len(args) > 0 && (args[0] == "--help" || args[0] == "-h") {
		fmt.Fprintln(out, usage)
		return 0
	}
	if len(args) == 0 {
		fmt.Fprintln(diag, usage)
		return 2
	}
	fs := flag.NewFlagSet("consumerpolicy", flag.ContinueOnError)
	var msg bytes.Buffer
	fs.SetOutput(&msg)
	root := fs.String("root", ".", "local checkout")
	err := fs.Parse(args[1:])
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprintln(out, usage)
		return 0
	}
	if err != nil || *root == "" {
		fmt.Fprintln(diag, usage)
		return 2
	}
	switch {
	case args[0] == "layout" && fs.NArg() == 0:
		err = layout(*root)
	case args[0] == "locks" && fs.NArg() == 2:
		err = locks(*root, fs.Arg(0), fs.Arg(1))
	default:
		fmt.Fprintln(diag, usage)
		return 2
	}
	if err != nil {
		fmt.Fprintln(diag, err)
		return 1
	}
	return 0
}
func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }
