// crypto-doctor lists what an RSA break, or a quantum computer, would do to the
// keys on this machine, and what to replace them with. It reads and never
// writes: it changes no key, no configuration and no file, and it prints the
// replacements as advice only.
package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/goccy/go-json"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/doctor"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

func main() { os.Exit(RunCLI(context.Background(), os.Args[1:], os.Stdout)) }

// RunCLI is main with its arguments and output made explicit.
func RunCLI(ctx context.Context, args []string, out io.Writer) int {
	flags := flag.NewFlagSet("crypto-doctor", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	home := flags.String("home", "", "home directory to scan (default: the current user's)")
	asJSON := flags.Bool("json", false, "print the findings as JSON")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return doctor.Report(out, []doctor.Finding{{Level: "ERR", Name: "crypto-arguments", Detail: "usage: crypto-doctor [--home <dir>] [--json]"}})
	}
	dir := *home
	if dir == "" {
		var err error
		if dir, err = os.UserHomeDir(); err != nil {
			return doctor.Report(out, []doctor.Finding{{Level: "ERR", Name: "crypto-home", Detail: "cannot find the home directory; pass --home"}})
		}
	}
	findings := doctor.Run(ctx, host.OS{HomeDir: dir})
	if *asJSON {
		b, err := json.MarshalIndent(findings, "", "  ")
		if err != nil {
			return 2
		}
		fmt.Fprintln(out, string(b))
		return exitCode(findings)
	}
	return doctor.Report(out, findings)
}

func exitCode(fs []doctor.Finding) int {
	return doctor.Report(io.Discard, fs)
}
