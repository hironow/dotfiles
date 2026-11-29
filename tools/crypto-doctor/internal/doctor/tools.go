package doctor

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// compareVersion compares dotted numeric versions: 1.24 equals 1.24.0.
func compareVersion(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

var (
	goVersion  = regexp.MustCompile(`\bgo(\d+(?:\.\d+)*)`)
	gpgVersion = regexp.MustCompile(`^gpg \(GnuPG\) (\d+(?:\.\d+)*)`)
)

// CollectTools asks the tools on PATH what they offer. What a tool lacks is
// INFO: the tool is often the OS's or a package manager's, and programs link
// their own copy, so it is advice, not a warning that a rebuild clears.
func CollectTools(ctx context.Context, in host.Inspector, b Baseline) []Finding {
	return []Finding{openssl(ctx, in, b), goTool(in, b), gnupg(ctx, in, b)}
}

func since(b Baseline, tool string) string {
	t, ok := b.Tool(tool)
	if !ok {
		return ""
	}
	return " (" + t.Feature + ": since " + t.Since + ", " + t.Source + ")"
}

func openssl(ctx context.Context, in host.Inspector, b Baseline) Finding {
	version, verr := in.Run(ctx, host.OpenSSLVersion)
	version = strings.TrimSpace(strings.SplitN(version, "\n", 2)[0])
	if verr != nil && version == "" {
		return Finding{"INFO", "crypto-tool-openssl", "openssl is not on PATH; not assessed."}
	}
	kems, err := in.Run(ctx, host.OpenSSLListKEM)
	if err == nil && strings.Contains(kems, "ML-KEM") {
		return Finding{"OK", "crypto-tool-openssl", version + ": lists ML-KEM. Programs that link their own TLS library are not covered by this line."}
	}
	return Finding{"INFO", "crypto-tool-openssl", version + ": does not list ML-KEM. OpenSSL 3.5.0 added it" + since(b, "openssl") + ". Programs that link their own TLS library are not covered by this line."}
}

func goTool(in host.Inspector, b Baseline) Finding {
	t, _ := b.Tool("go")
	out, err := in.GoToolchain()
	if errors.Is(err, host.ErrNotGoCommand) {
		return Finding{"INFO", "crypto-tool-go", "the go on PATH is a shim or a wrapper, not the Go command; it is not run (running go writes Go's telemetry counters), so its version is not assessed. Run `go version` yourself: Go " + t.Since + " and later offer X25519MLKEM768 in TLS by default" + since(b, "go") + "."}
	}
	m := goVersion.FindStringSubmatch(out)
	if err != nil || m == nil {
		return Finding{"INFO", "crypto-tool-go", "go is not on PATH; not assessed."}
	}
	if compareVersion(m[1], t.Since) >= 0 {
		return Finding{"OK", "crypto-tool-go", "go" + m[1] + ": programs built with it offer X25519MLKEM768 in TLS by default" + since(b, "go") + "."}
	}
	return Finding{"INFO", "crypto-tool-go", "go" + m[1] + ": older than Go " + t.Since + "; its TLS offers no post-quantum key exchange by default" + since(b, "go") + "."}
}

func gnupg(ctx context.Context, in host.Inspector, b Baseline) Finding {
	out, err := in.Run(ctx, host.GPGVersion)
	m := gpgVersion.FindStringSubmatch(strings.TrimSpace(out))
	if err != nil || m == nil {
		return Finding{"INFO", "crypto-tool-gnupg", "gpg is not on PATH; not assessed."}
	}
	t, _ := b.Tool("gnupg")
	note := " GnuPG has no post-quantum signature; signatures stay ECC (ed25519)."
	if compareVersion(m[1], t.Since) >= 0 {
		return Finding{"OK", "crypto-tool-gnupg", "GnuPG " + m[1] + ": can make ECC+Kyber encryption keys (2.5 is a development branch; recipients need it too). Add one with `gpg --edit-key <key>` then `addkey` (the Kyber variants are listed from 2.5.12)" + since(b, "gnupg") + "." + note}
	}
	return Finding{"INFO", "crypto-tool-gnupg", "GnuPG " + m[1] + ": no post-quantum encryption key; GnuPG 2.5.1 or later can make ECC+Kyber keys" + since(b, "gnupg") + "." + note}
}
