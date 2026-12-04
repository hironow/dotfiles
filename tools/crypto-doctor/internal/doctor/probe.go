package doctor

import (
	"context"
	"strings"
	"time"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// ProbeHosts are the servers --probe connects to: where this repository's
// code and tools come from. One TLS handshake each; no request is sent.
var ProbeHosts = []string{"github.com", "raw.githubusercontent.com", "storage.googleapis.com"}

// p256 is how host names an ECDSA key on the curve P-256 (keyName).
const p256 = "ECDSA P-256"

// CollectTLS reports the key exchange, the certificate key and the CA keys of
// the chain of each host, the CA keys against Chrome's distrust of P-256 CA
// keys (baseline policy chrome-p256-ca-distrust). owner is Vendor for the
// fixed hosts of --probe (not ours), and Site for the hosts named with
// --probe-host, which may be the operator's own: their lines name no owner.
// Either way what a server lacks is INFO: the doctor does not know who runs it.
func CollectTLS(ctx context.Context, p host.Prober, hosts []string, b Baseline, owner Managed) []Finding {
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
			out = append(out, Finding{"INFO", "crypto-tls", h + ": " + r.Version + " with " + r.Group + ": no post-quantum key exchange offered by the server; traffic to it can be recorded now and decrypted later. " + kexOwner(owner)})
		}
		if r.LeafKey != "" {
			algo := r.LeafKey
			bits := 0
			if len(algo) > 4 && algo[:4] == "RSA " {
				algo = "RSA"
			}
			f := Classify(Asset{Source: "tls-cert", Where: h, Algo: firstWord(algo), Bits: bits, Kind: Signature, Managed: owner})
			f.Detail = h + " (" + r.LeafKey + ", signature): " + tail(f.Detail)
			if r.LeafKey == p256 {
				f.Detail += " Chrome asks site operators to move server keys off P-256."
			}
			out = append(out, f)
		}
		out = append(out, chainFinding(h, r.CAs, b, owner))
	}
	return out
}

// chainFinding names every CA of the chain with its key type, then says
// whether one of them is an ECDSA P-256 CA key that Chrome intends to stop
// trusting.
func chainFinding(h string, cas []host.ChainCA, b Baseline, owner Managed) Finding {
	const name = "crypto-tls-chain"
	if len(cas) == 0 {
		return Finding{"INFO", name, h + ": the CAs of its chain are not known; not assessed against Chrome's distrust of ECDSA P-256 CA keys."}
	}
	names := make([]string, len(cas))
	var hasP256 bool
	for i, c := range cas {
		names[i] = c.Name + " (" + c.Key + ")"
		hasP256 = hasP256 || c.Key == p256
	}
	detail := h + ": chain as this machine verifies it (a browser with another root store can build another): " + strings.Join(names, " <- ") + "."
	if !hasP256 {
		return Finding{"INFO", name, detail + " No CA key in it is ECDSA P-256."}
	}
	chrome, _ := b.Policy("chrome-p256-ca-distrust")
	return Finding{"INFO", name, detail + " It has an ECDSA P-256 CA key: Chrome intends to stop trusting P-256 CA keys as of " +
		chrome.Effective.Format(time.DateOnly) + " (" + chrome.Source + "), so the site needs a certificate from a CA without a P-256 key before then. " + chainOwner(owner)}
}

func kexOwner(owner Managed) string {
	if owner == Site {
		return "Whoever runs the server can offer X25519MLKEM768."
	}
	return "Not ours to change."
}

func chainOwner(owner Managed) string {
	if owner == Site {
		return "Whoever runs the site gets it (with a CDN that manages the certificate, from the CA the CDN picks)."
	}
	return "The server's owner replaces it; not ours to change."
}

func firstWord(s string) string {
	for i, r := range s {
		if r == ' ' {
			return s[:i]
		}
	}
	return s
}
