package doctor

import (
	"context"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// ProbeHosts are the servers --probe connects to: where this repository's
// code and tools come from. One TLS handshake each; no request is sent.
var ProbeHosts = []string{"github.com", "raw.githubusercontent.com", "storage.googleapis.com"}

// CollectTLS reports the key exchange and the certificate key of each host.
// The servers are not ours: what they lack is INFO.
func CollectTLS(ctx context.Context, p host.Prober, hosts []string) []Finding {
	var out []Finding
	for _, h := range hosts {
		r, err := p.Probe(ctx, h)
		if err != nil {
			out = append(out, Finding{"INFO", "crypto-tls", h + ": no handshake (" + err.Error() + "); not assessed."})
			continue
		}
		if isPostQuantum(r.Group) {
			out = append(out, Finding{"OK", "crypto-tls", h + ": " + r.Version + " with " + r.Group + ": a post-quantum hybrid key exchange."})
		} else {
			out = append(out, Finding{"INFO", "crypto-tls", h + ": " + r.Version + " with " + r.Group + ": no post-quantum key exchange offered by the server; traffic to it can be recorded now and decrypted later. Not ours to change."})
		}
		if r.LeafKey != "" {
			algo := r.LeafKey
			bits := 0
			if len(algo) > 4 && algo[:4] == "RSA " {
				algo = "RSA"
			}
			f := Classify(Asset{Source: "tls-cert", Where: h, Algo: firstWord(algo), Bits: bits, Kind: Signature, Managed: Vendor})
			f.Detail = h + " (" + r.LeafKey + ", signature): " + tail(f.Detail)
			out = append(out, f)
		}
	}
	return out
}

func firstWord(s string) string {
	for i, r := range s {
		if r == ' ' {
			return s[:i]
		}
	}
	return s
}
