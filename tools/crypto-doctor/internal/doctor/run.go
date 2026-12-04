package doctor

import (
	"context"
	"time"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

const premise = "ECC alone does not survive a quantum computer: Shor's algorithm breaks RSA and ECC (ECDSA, ECDH, Ed25519, X25519) alike. " +
	"Moving off RSA to ECC helps only if RSA alone is broken. Against a quantum computer the replacement is post-quantum: ML-KEM (FIPS 203) for key exchange, " +
	"ML-DSA (FIPS 204) and SLH-DSA (FIPS 205) for signatures, in hybrid form while the world moves. " +
	"AES-256 and SHA-256 or larger are not affected. Key exchange and encryption come first (harvest now, decrypt later); signatures can wait."

// Run collects every asset of the machine. It reads and never writes. A nil
// prober means no network: TLS servers are probed only when one is given.
func Run(ctx context.Context, in host.Inspector, p host.Prober, now time.Time) []Finding {
	b := Embedded()
	out := []Finding{{"INFO", "crypto-premise", premise}, b.ReviewFinding(now)}
	out = append(out, CollectSSH(ctx, in)...)
	out = append(out, CollectAgent(ctx, in)...)
	out = append(out, CollectGPG(ctx, in)...)
	certs, storeRead := CollectCerts(in, now)
	out = append(out, certs...)
	out = append(out, CollectTools(ctx, in, b)...)
	out = append(out, AnchorFindings(b, now)...)
	if p != nil {
		out = append(out, CollectTLS(ctx, p, ProbeHosts, b, Vendor)...)
	}
	return append(out, Finding{"INFO", "crypto-coverage", coverage(in.GOOS(), isWSL(in), storeRead)})
}

// RunHosts checks only the TLS of the hosts the operator named with
// --probe-host: one handshake each, no request. It does not scan the machine.
func RunHosts(ctx context.Context, p host.Prober, hosts []string, now time.Time) []Finding {
	b := Embedded()
	out := []Finding{{"INFO", "crypto-premise", premise}, b.ReviewFinding(now)}
	out = append(out, CollectTLS(ctx, p, hosts, b, Site)...)
	return append(out, Finding{"INFO", "crypto-coverage", "checked only the TLS of the hosts named with --probe-host: one handshake each, no request. " +
		"This machine's keys, configuration and tools were not scanned (run crypto-doctor without --probe-host for that). " +
		"Each chain is the one this machine builds from its own roots; a browser with another root store can build another. " +
		"Absence of a WARN above is not a clean bill of health."})
}
