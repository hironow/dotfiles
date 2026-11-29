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
	help := flags.Bool("help", false, "explain what the doctor reads and prints")
	flags.BoolVar(help, "h", false, "explain what the doctor reads and prints")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return doctor.Report(out, []doctor.Finding{{Level: "ERR", Name: "crypto-arguments", Detail: "usage: crypto-doctor [--home <dir>] [--json]"}})
	}
	if *help {
		fmt.Fprint(out, helpText)
		return 0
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

// helpText is the doctor's documentation: the code is the spec (ADR-0092), so
// it lives here, next to what it describes, and not in a hand-written page.
const helpText = `crypto-doctor lists what a break of RSA, or a quantum computer, would do to
the keys on this machine, and what to replace them with. It reads and
never writes: it changes no key, no configuration and no file, and it prints
the replacements as advice only.

usage: crypto-doctor [--home <dir>] [--json]

  --home <dir>  scan another home directory (default: the current user's)
  --json        print the findings as JSON

ECC alone does not survive a quantum computer: Shor's algorithm breaks RSA and
ECC (ECDSA, ECDH, Ed25519, X25519) alike. Moving off RSA to ECC helps only if
RSA alone is broken. Against a quantum computer the replacement is
post-quantum: ML-KEM (FIPS 203) for key exchange, ML-DSA (FIPS 204) and
SLH-DSA (FIPS 205) for signatures. AES-256 and SHA-256 or larger are not
affected. Key exchange and encryption come first (harvest now, decrypt later);
signatures can wait. Every finding gives both verdicts.

Levels (exit 0 for OK and INFO, 1 when a WARN remains, 2 for ERR):
  WARN  a key of yours, replaceable now; the replacement clears it
  INFO  not yours to replace (keys of others, host and vendor keys), or nothing
        to replace it with yet (no deployable post-quantum signature in SSH or
        GnuPG); it says what to track
  OK    already post-quantum or hybrid

What it reads: ~/.ssh (public keys whole; private keys by their first line
only; authorized_keys and known_hosts by key type), ssh -Q kex, git config
--get of commit.gpgsign, gpg.format and user.signingkey, and the GnuPG public
keyring. gpg never runs on your ~/.gnupg (it creates files there even to
list): the public keyring file is copied to a private temporary directory, gpg
runs there, and the directory is removed. Private keys are not copied. Nothing
from a key body is printed. Commands run with a fixed environment, a time
limit and an output cap.
`
