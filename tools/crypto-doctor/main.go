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
	"net"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/goccy/go-json"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/doctor"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

func main() { os.Exit(RunCLI(context.Background(), os.Args[1:], os.Stdout)) }

// RunCLI is main with its arguments and output made explicit.
func RunCLI(ctx context.Context, args []string, out io.Writer) int {
	return runCLI(ctx, args, out, host.TLSProber{})
}

// usage is the line a wrong argument gets.
const usage = "usage: crypto-doctor [--home <dir>] [--json] [--probe] [--summary] [--source <tools/crypto-doctor>] | crypto-doctor --probe-host <host[:port]>... [--json] [--source <tools/crypto-doctor>]"

// runCLI is RunCLI with the prober given, so tests use no network. The prober
// is used only when --probe or --probe-host asks for it.
func runCLI(ctx context.Context, args []string, out io.Writer, prober host.Prober) int {
	flags := flag.NewFlagSet("crypto-doctor", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	home := flags.String("home", "", "home directory to scan (default: the current user's)")
	asJSON := flags.Bool("json", false, "print the findings as JSON")
	help := flags.Bool("help", false, "explain what the doctor reads and prints")
	flags.BoolVar(help, "h", false, "explain what the doctor reads and prints")
	source := flags.String("source", "", "the tools/crypto-doctor directory: warn and stop when this binary was not built from it")
	summary := flags.Bool("summary", false, "fold repeated INFO lines (what just doctor prints)")
	probe := flags.Bool("probe", false, "also make one TLS handshake with each of a few fixed servers (uses the network)")
	var named probeHosts
	flags.Var(&named, "probe-host", "check only the TLS of this host[:port] (repeatable, at most 16; uses the network)")
	if err := flags.Parse(args); err != nil {
		return argumentError(out, err.Error()+"; "+usage)
	}
	if flags.NArg() != 0 {
		return argumentError(out, usage)
	}
	set := map[string]bool{}
	flags.Visit(func(f *flag.Flag) { set[f.Name] = true })
	if set["probe-host"] && (*probe || set["home"] || *summary) {
		return argumentError(out, "--probe-host checks only the hosts it names: it does not take --probe, --home or --summary. "+usage)
	}
	if *help {
		fmt.Fprint(out, helpText)
		return 0
	}
	if *source != "" && !SourceMatches(*source) {
		return doctor.Report(out, []doctor.Finding{{Level: "WARN", Name: "crypto-build", Detail: "missing or changed source, or a stale binary: run just crypto-doctor-build; no finding is reported until then"}})
	}
	if set["probe-host"] {
		return writeFindings(out, doctor.RunHosts(ctx, prober, named.hosts, time.Now()), *asJSON)
	}
	dir := *home
	if dir == "" {
		var err error
		if dir, err = os.UserHomeDir(); err != nil {
			return doctor.Report(out, []doctor.Finding{{Level: "ERR", Name: "crypto-home", Detail: "cannot find the home directory; pass --home"}})
		}
	}
	var fixed host.Prober
	if *probe {
		fixed = prober
	}
	findings := doctor.Run(ctx, host.OS{HomeDir: dir}, fixed, time.Now())
	if *summary {
		findings = doctor.Summarize(findings)
	}
	return writeFindings(out, findings, *asJSON)
}

// writeFindings writes the findings as lines or as JSON and returns the exit code.
func writeFindings(out io.Writer, findings []doctor.Finding, asJSON bool) int {
	if asJSON {
		b, err := json.MarshalIndent(findings, "", "  ")
		if err != nil {
			return 2
		}
		fmt.Fprintln(out, string(b))
		return exitCode(findings)
	}
	return doctor.Report(out, findings)
}

func argumentError(out io.Writer, detail string) int {
	return doctor.Report(out, []doctor.Finding{{Level: "ERR", Name: "crypto-arguments", Detail: detail}})
}

func exitCode(fs []doctor.Finding) int {
	return doctor.Report(io.Discard, fs)
}

// maxProbeHosts keeps --probe-host a check of a few named sites, not a scan.
const maxProbeHosts = 16

// hostName is a DNS name or an IPv4 address: letters, digits and hyphens in
// dot-separated labels, no label starting or ending with a hyphen.
var hostName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// probeHosts collects the --probe-host values: each checked, lowercased, the
// default port 443 dropped, and each host kept once.
type probeHosts struct{ hosts []string }

func (p *probeHosts) String() string { return strings.Join(p.hosts, ",") }

func (p *probeHosts) Set(v string) error {
	target, err := parseProbeHost(v)
	if err != nil {
		return err
	}
	if slices.Contains(p.hosts, target) {
		return nil
	}
	if len(p.hosts) == maxProbeHosts {
		return fmt.Errorf("at most %d hosts", maxProbeHosts)
	}
	p.hosts = append(p.hosts, target)
	return nil
}

// parseProbeHost accepts "name" or "name:port" (port 1 to 65535) and returns
// "name" or "name:port", with port 443 dropped. A URL, a path, a user, a space
// or an IPv6 address is refused.
func parseProbeHost(v string) (string, error) {
	name, port := strings.ToLower(v), ""
	if strings.ContainsAny(name, "/@[] \t") {
		return "", fmt.Errorf("not a host[:port] (a URL, a path, a user or an IPv6 address is not taken): %q", v)
	}
	if strings.Contains(name, ":") {
		h, pt, err := net.SplitHostPort(name)
		if err != nil {
			return "", fmt.Errorf("not a host[:port]: %q", v)
		}
		n, err := strconv.Atoi(pt)
		if err != nil || n < 1 || n > 65535 {
			return "", fmt.Errorf("not a port: %q", v)
		}
		name, port = h, pt
	}
	if len(name) > 253 || !hostName.MatchString(name) {
		return "", fmt.Errorf("not a host name: %q", v)
	}
	if port == "" || port == "443" {
		return name, nil
	}
	return name + ":" + port, nil
}

// helpText is the doctor's documentation: the code is the spec (ADR-0092), so
// it lives here, next to what it describes, and not in a hand-written page.
const helpText = `crypto-doctor lists what a break of RSA, or a quantum computer, would do to
the keys on this machine, and what to replace them with. It reads and
never writes: it changes no key, no configuration and no file, and it prints
the replacements as advice only.

usage: crypto-doctor [--home <dir>] [--json] [--probe] [--summary] [--source <dir>]
       crypto-doctor --probe-host <host[:port]>... [--json] [--source <dir>]

  --home <dir>  scan another home directory (default: the current user's);
                ssh and GnuPG are still judged with this machine's tools, so
                from WSL run the doctor in a Windows shell for the Windows side
  --json        print the findings as JSON
  --probe       also make one TLS handshake with each of github.com,
                raw.githubusercontent.com and storage.googleapis.com (uses the
                network; no request is sent). It reports the key exchange, the
                server's key, and every CA of the chain this machine verifies
                with its key type, naming an ECDSA P-256 CA key that Chrome
                intends to stop trusting (the chrome-p256-ca-distrust policy)
  --probe-host <host[:port]>
                check only the TLS of the hosts named, your own sites for one
                (repeat it, at most 16; port 443 when none is named; uses the
                network): the same handshake and lines as --probe, worded
                without assuming who runs the server, and no scan of this
                machine. A name or an IPv4 address; not a URL or IPv6. Not
                with --probe, --home or --summary
  --summary     fold repeated INFO lines into one (what just doctor prints)
  --source <dir>
                the tools/crypto-doctor directory; when this binary was not
                built from it, warn (crypto-build) and report nothing else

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

What it reads:
  - ~/.ssh: public keys whole; private keys by their first line only;
    authorized_keys and known_hosts by key type.
  - KexAlgorithms in ~/.ssh/config, then the system ssh_config
    (/etc/ssh/ssh_config, or %ProgramData%\ssh\ssh_config on Windows), with
    their Includes, in the order ssh reads them; the first value wins. A Host
    or Match block is named, not judged for every host.
  - The key exchange ssh offers first (ssh -F none -G localhost: the built-in
    defaults, reading no config file and connecting nowhere) and the ones it
    supports (ssh -Q kex).
  - The public keys an ssh agent holds (ssh-add -L, the only command given
    SSH_AUTH_SOCK; on Windows the system OpenSSH's ssh-add, which reaches the
    Windows agent). A key is named by its fingerprint, never by its comment.
    INFO only: where the agent gets a key (~/.ssh, a password manager, the
    OS keychain) is not known, so a new key would not clear it.
  - git config --get of commit.gpgsign, gpg.format and user.signingkey, and
    the GnuPG public keyring.
  - On Windows, the certificate store CurrentUser\My, through the Windows API
    (no process): opened read-only and only if it exists, so nothing is
    created; no private key is opened. A certificate is named by the start of
    its thumbprint, never by its subject. INFO only: the issuer decides the
    key type.
  - On Linux, WSL_DISTRO_NAME and /proc/sys/kernel/osrelease, to say that the
    Windows side is not scanned from WSL.
  - Tools on PATH: whether openssl lists ML-KEM, the version of gpg (in an
    empty temporary GNUPGHOME), and the version of go. go is never run: even
    go version writes Go's telemetry counters. Its version is read from the
    build record inside the binary, so a shim or a wrapper (mise, aqua) is
    named and not assessed.

Which release added which feature is in internal/doctor/baseline.json, with
its primary source and the date it was checked; past its reviewBy date the
doctor warns. The same file holds the outside rules the advice follows, each
with its source: Chrome intends to stop trusting ECDSA P-256 CA keys as of
2027-03-15 and asks servers to move off P-256, so a certificate is advised
onto P-384 (CNSA 1.0), never P-256. The network is used only with --probe
or --probe-host.

gpg never runs on your ~/.gnupg (it creates files there even to list): the
public keyring file is copied to a private temporary directory, gpg runs
there, and the directory is removed. Private keys are not copied. Nothing from
a key body is printed. Commands run with a fixed environment, a time limit and
an output cap.
`
