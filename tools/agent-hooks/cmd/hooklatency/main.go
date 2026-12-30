// Command hooklatency measures the agent-hook release.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/latency"
)

type options struct {
	runs         int
	project      string
	binary, only string
	budget       time.Duration
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		if arg == "--help" || arg == "-h" {
			fmt.Fprintln(stdout, "usage: hooklatency [--root DIR | --project DIR] [--binary PATH] [--runs N] [--only REGEXP] [--budget DURATION]\nMeasure hook timings in the selected local checkout. --project is the legacy name.")
			return 0
		}
	}
	config, cases, err := parse(args)
	// The file log works on Windows now, but every sample still goes
	// through /bin/sh (process.go), which native Windows has not.
	if err == nil && runtime.GOOS == "windows" {
		err = errors.New("hooklatency measures through /bin/sh, which native Windows has not: run it in WSL")
	}
	if err != nil {
		fmt.Fprintln(stderr, "hooklatency:", err)
		return 2
	}
	rows, err := execute(config, cases)
	if err != nil {
		fmt.Fprintln(stderr, "hooklatency:", err)
		return 2
	}
	if _, err := io.WriteString(stdout, table(rows, config.budget, runtime.GOOS, runtime.GOARCH, runtime.Version(), config.runs)); err != nil {
		fmt.Fprintln(stderr, "hooklatency: write report:", err)
		return 2
	}
	for _, row := range rows {
		if !latency.WithinBudget(latency.Percentile(row.Binary, 95), config.budget) {
			return 1
		}
	}
	return 0
}

func parse(args []string) (options, []latency.Case, error) {
	var config options
	flags := flag.NewFlagSet("hooklatency", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.IntVar(&config.runs, "runs", 200, "rounds per case")
	root := flags.String("root", "", "local checkout (default: git root)")
	flags.StringVar(&config.project, "project", "", "legacy name for --root")
	flags.StringVar(&config.binary, "binary", "", "agent-hook path (default: build once)")
	flags.StringVar(&config.only, "only", "", "case name regexp")
	flags.DurationVar(&config.budget, "budget", 15*time.Millisecond, "maximum p95")
	if err := flags.Parse(args); err != nil {
		return config, nil, err
	}
	if *root != "" {
		if config.project != "" && config.project != *root {
			return config, nil, errors.New("conflicting --root and --project")
		}
		config.project = *root
	}
	if flags.NArg() != 0 || config.runs <= 0 || config.budget < 0 {
		return config, nil, errors.New("expected flags only, positive --runs, and nonnegative --budget")
	}
	cases, err := latency.Select(config.only)
	return config, cases, err
}
