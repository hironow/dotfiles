// Command tofu-plan-summary shows a saved OpenTofu plan by action and address,
// and holds it to what was reviewed. It never prints an attribute value: a plan
// is dense with project ids and emails, and this repository is public.
//
// It reads `tofu show -json PLANFILE` on stdin. Exit 0 means that every
// requirement holds, 1 that one is broken, and 2 that the plan or the arguments
// cannot be read.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/tofu-plan-summary/internal/planreview"
)

// savedPlan names the fields to decode, and so keeps every value out.
type savedPlan struct {
	ResourceChanges []struct {
		Address string `json:"address"`
		Type    string `json:"type"`
		Name    string `json:"name"`
		Change  struct {
			Actions []string `json:"actions"`
		} `json:"change"`
	} `json:"resource_changes"`
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	var need planreview.Requirements
	flags := flag.NewFlagSet("tofu-plan-summary", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.BoolVar(&need.CreatesOnly, "creates-only", false, "fail if the plan updates, deletes or forgets anything (a first apply only creates)")
	flags.Func("expect-prefix", "require every changed resource name to start with this `PREFIX` (repeatable)", func(prefix string) error {
		need.Prefixes = append(need.Prefixes, prefix)
		return nil
	})
	flags.Func("expect-changes", "require exactly the changes in `FILE`: one '<action> <address>' per line, '#' for a comment", func(path string) error {
		need.Reviewed = readReviewed(path)
		return nil
	})
	if err := flags.Parse(args); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	if flags.NArg() > 0 {
		fmt.Fprintf(stderr, "tofu-plan-summary: unexpected argument %q; the plan comes on stdin\n", flags.Arg(0))
		return 2
	}

	changes, err := readChanges(stdin)
	if err != nil {
		fmt.Fprintf(stderr, "tofu-plan-summary: %v\n", err)
		return 2
	}
	violations := need.Violations(changes)
	fmt.Fprint(stdout, planreview.Summary(changes))
	if len(violations) == 0 {
		return 0
	}
	fmt.Fprintln(stderr, "tofu-plan-summary: FAILED")
	for _, violation := range violations {
		fmt.Fprintf(stderr, "  - %s\n", violation)
	}
	return 1
}

func readReviewed(path string) *planreview.ReviewedList {
	text, err := os.ReadFile(path)
	if err != nil {
		return &planreview.ReviewedList{Source: path, Unreadable: err.Error()}
	}
	return &planreview.ReviewedList{Source: path, Text: string(text)}
}

// readChanges leaves the decoder's error out: it may quote the input.
func readChanges(stdin io.Reader) ([]planreview.Change, error) {
	data, err := io.ReadAll(stdin)
	if err != nil {
		return nil, fmt.Errorf("cannot read the plan: %w", err)
	}
	var plan *savedPlan
	if err := json.Unmarshal(data, &plan); err != nil || plan == nil {
		return nil, errors.New("stdin is not the JSON object that `tofu show -json PLANFILE` prints")
	}
	var planned []planreview.Change
	for _, c := range plan.ResourceChanges {
		planned = append(planned, planreview.Change{Address: c.Address, Type: c.Type, Name: c.Name, Actions: c.Change.Actions})
	}
	return planreview.List(planned)
}
