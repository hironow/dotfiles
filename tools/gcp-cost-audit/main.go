// Command gcp-cost-audit reads a GCP project and names what has no bound: what
// is kept forever, what bills while idle, and what nobody would notice.
//
// It only lists and describes. The project and the billing account are
// arguments, so no id enters a tracked file. The report names resources: keep
// it on this machine. Fix a finding through IaC, never by hand.
//
// Exit 0 means that everything has a bound, 1 that something has none or could
// not be verified, and 2 a wrong argument.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/gcp-cost-audit/internal/costaudit"
)

const usage = `usage: gcp-cost-audit PROJECT [--billing-account ID] [--location REGION]
`

// cloud answers one read-only gcloud command with the JSON that it prints.
type cloud interface {
	Read(args []string) ([]byte, error)
}

// gcloud is the installed command. The time limit covers one command.
type gcloud struct{ limit time.Duration }

func (g gcloud) Read(args []string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), g.limit)
	defer cancel()
	cmd := exec.CommandContext(ctx, "gcloud", args...) //nolint:gosec // G204: the core builds the list, and NewRequest checked the ids
	cmd.WaitDelay = time.Second
	return cmd.Output()
}

func main() {
	os.Exit(run(os.Args[1:], gcloud{3 * time.Minute}, os.Stdout, os.Stderr))
}

func run(args []string, project cloud, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("gcp-cost-audit", flag.ContinueOnError)
	flags.SetOutput(stderr)
	flags.Usage = func() { fmt.Fprint(stderr, usage) }
	billing := flags.String("billing-account", "", "")
	location := flags.String("location", "", "")
	if err := flags.Parse(args[min(1, len(args)):]); errors.Is(err, flag.ErrHelp) {
		return 0
	} else if err != nil {
		return 2
	}
	var id string
	if len(args) > 0 {
		id = args[0]
	}
	request, err := costaudit.NewRequest(id, *billing, *location)
	if err == nil && flags.NArg() > 0 {
		err = fmt.Errorf("unexpected argument %q", flags.Arg(0))
	}
	if err != nil {
		fmt.Fprintf(stderr, "gcp-cost-audit: %v\n%s", err, usage)
		return 2
	}

	lines := costaudit.Report(request, ask(project, request))
	summary, clear := costaudit.Summary(lines)
	for _, line := range lines {
		fmt.Fprintln(stdout, line)
	}
	fmt.Fprintf(stdout, "\n%s\n", summary)
	if !clear {
		return 1
	}
	return 0
}

// ask runs one command at a time: each gcloud is a whole Python process.
func ask(project cloud, request costaudit.Request) costaudit.Answers {
	var seen costaudit.Answers
	target := map[costaudit.Probe]any{
		costaudit.Repositories: &seen.Repositories,
		costaudit.Buckets:      &seen.Buckets,
		costaudit.Disks:        &seen.Disks,
		costaudit.Addresses:    &seen.Addresses,
		costaudit.SQL:          &seen.SQL,
		costaudit.Clusters:     &seen.Clusters,
		costaudit.Schedulers:   &seen.Schedulers,
		costaudit.Budgets:      &seen.Budgets,
	}
	for _, query := range request.Queries() {
		if err := read(project, query.Args, target[query.Probe]); err != nil {
			seen.Unreadable = append(seen.Unreadable, query.Probe)
		}
	}
	for i := range seen.Repositories {
		repository := &seen.Repositories[i]
		if err := read(project, request.Describe(repository.Name), repository); err != nil {
			seen.Unreadable = append(seen.Unreadable, costaudit.Repositories)
			break
		}
	}
	return seen
}

// read takes silence as an empty list: some gcloud lists print nothing at all.
func read(project cloud, args []string, target any) error {
	out, err := project.Read(args)
	if err != nil || len(out) == 0 {
		return err
	}
	return json.Unmarshal(out, target)
}
