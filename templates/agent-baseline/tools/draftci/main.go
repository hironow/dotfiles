// draftci checks the draft pull_request case; it never runs workflow code.
package main

import (
	"agent-baseline/tools/draftci/internal/draft"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// Emit only fixed tags and workflow fields. Base64 preserves quoted expressions and newlines.
const projection = `explode(.) | (
 (((.on | select(kind == "map") | keys | .[]), (.on | select(kind == "seq") | .[]), (.on | select(kind == "scalar"))) | ["event", .]),
 ((.on | select(kind == "map") | .pull_request.types // [] | .[]) | ["type", .]),
 (.jobs | to_entries | .[] | ["job", .key, ((.value.if | select(. != null) | tostring) // "" | @base64), ([.value.needs // []] | flatten | join(",")), ([.value.steps[]?.uses // "" | select(test("^github/codeql-action/(init|analyze)@"))] | length)])
 ) | @tsv`

func checkFile(path string) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer root.Close()
	file, err := root.Open(filepath.Base(path))
	if err != nil {
		return err
	}
	defer file.Close()
	cmd := exec.Command("yq", "--security-disable-env-ops", "--security-disable-file-ops", "-r", projection, "-")
	cmd.Stdin = file
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		return fmt.Errorf("read workflow with mikefarah/yq v4: %w", err)
	}
	return draft.CheckProjection(string(out))
}

func checkDir(dir string) error {
	files, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	count := 0
	var issues []error
	for _, f := range files {
		ext := filepath.Ext(f.Name())
		if f.IsDir() || (ext != ".yml" && ext != ".yaml") {
			continue
		}
		count++
		if err := checkFile(filepath.Join(dir, f.Name())); err != nil {
			issues = append(issues, fmt.Errorf("%s: %w", f.Name(), err))
		}
	}
	if count == 0 {
		return errors.New("no workflow YAML files")
	}
	return errors.Join(issues...)
}

func main() {
	const usage = "usage: draftci [--root DIR | WORKFLOW_DIRECTORY]\nRead-only: check .github/workflows beneath DIR (default: current directory), or an explicit workflow directory."
	fs := flag.NewFlagSet("draftci", flag.ContinueOnError)
	fs.Usage = func() { fmt.Fprintln(fs.Output(), usage) }
	root := fs.String("root", ".", "local checkout")
	if err := fs.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return
		}
		os.Exit(2)
	}
	dir := filepath.Join(*root, ".github", "workflows")
	if fs.NArg() > 1 || fs.NArg() == 1 && fs.NFlag() > 0 || *root == "" {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	if fs.NArg() == 1 {
		dir = fs.Arg(0)
	}
	if err := checkDir(dir); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
