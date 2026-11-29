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

const coverage = "not scanned yet: certificate files, the OS trust store, the Windows certificate store, and TLS servers unless --probe is given. The repository's OpenPGP signing keys come from a reviewed record that CI checks against the checkout (repo-lint crypto-anchors); its other trust paths are not in the record yet: Sigstore attestations (uv in the dev container) and Apple notarization (the macOS AWS CLI). " +
	"Absence of a WARN above is not a clean bill of health."

// Run collects every asset of the machine. It reads and never writes. A nil
// prober means no network: TLS servers are probed only when one is given.
func Run(ctx context.Context, in host.Inspector, p host.Prober, now time.Time) []Finding {
	b := Embedded()
	out := []Finding{{"INFO", "crypto-premise", premise}, b.ReviewFinding(now)}
	out = append(out, CollectSSH(ctx, in)...)
	out = append(out, CollectGPG(ctx, in)...)
	out = append(out, CollectTools(ctx, in, b)...)
	out = append(out, AnchorFindings(b, now)...)
	if p != nil {
		out = append(out, CollectTLS(ctx, p, ProbeHosts)...)
	}
	return append(out, Finding{"INFO", "crypto-coverage", coverage})
}
