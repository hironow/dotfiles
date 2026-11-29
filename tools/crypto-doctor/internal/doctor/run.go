package doctor

import (
	"context"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

const premise = "ECC alone does not survive a quantum computer: Shor's algorithm breaks RSA and ECC (ECDSA, ECDH, Ed25519, X25519) alike. " +
	"Moving off RSA to ECC helps only if RSA alone is broken. Against a quantum computer the replacement is post-quantum: ML-KEM (FIPS 203) for key exchange, " +
	"ML-DSA (FIPS 204) and SLH-DSA (FIPS 205) for signatures, in hybrid form while the world moves. " +
	"AES-256 and SHA-256 or larger are not affected. Key exchange and encryption come first (harvest now, decrypt later); signatures can wait."

const coverage = "not scanned yet: TLS endpoints and certificates, the OS trust store, Windows certificate store, the repository (Cloud KMS, apt keys, signing in CI), and tool versions. " +
	"Absence of a WARN above is not a clean bill of health."

// Run collects every asset of the machine. It reads and never writes.
func Run(ctx context.Context, in host.Inspector) []Finding {
	out := []Finding{{"INFO", "crypto-premise", premise}}
	out = append(out, CollectSSH(ctx, in)...)
	out = append(out, CollectGPG(ctx, in)...)
	return append(out, Finding{"INFO", "crypto-coverage", coverage})
}
