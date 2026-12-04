package doctor

import (
	"fmt"
	"strings"
)

// Kind is what an asset protects. A key exchange or an encryption key is
// exposed to "harvest now, decrypt later": the ciphertext can be recorded
// today and opened once the break exists. A signature can only be forged after
// the break, so it can wait.
type Kind string

const (
	KeyExchange Kind = "key exchange"
	Encryption  Kind = "encryption"
	Signature   Kind = "signature"
)

// Managed says who can replace the asset.
type Managed int

const (
	Self   Managed = iota // a key of this machine's operator
	Remote                // a key of someone else (an authorized_keys entry)
	Vendor                // a vendor or OS key (a host key, a root CA)
	Agent                 // a key an ssh agent holds; where the agent gets it is not known
	Issued                // a certificate a CA issued; the issuer decides its key type
	Site                  // the certificate of a server named with --probe-host; who runs it is not known
)

// siteKey is what to do about the certificate key of a server named with
// --probe-host: it may be the operator's own site, so it names no owner.
const siteKey = "Whoever makes the next certificate's key picks its type: the site's operator, or a CDN that manages the certificate for the site."

// Asset is one thing found on the machine. Where is already redacted ("~").
type Asset struct {
	Source  string // ssh-key, gpg-key, ssh-authorized, ssh-host, ssh-kex
	Where   string
	Algo    string // RSA, DSA, ECDSA, Ed25519, ECDH, X25519, or a post-quantum name
	Bits    int    // 0 when not known
	Kind    Kind
	Managed Managed
}

func isRSA(a string) bool { return a == "RSA" }

func isPostQuantum(a string) bool {
	l := strings.ToLower(a)
	return strings.Contains(l, "mlkem") || strings.Contains(l, "ml-kem") ||
		strings.Contains(l, "ml-dsa") || strings.Contains(l, "slh-dsa") ||
		strings.Contains(l, "sntrup")
}

func isEllipticCurve(a string) bool {
	switch a {
	case "ECDSA", "Ed25519", "EdDSA", "ECDH", "X25519", "X448", "Ed448":
		return true
	}
	return false
}

// Classify says what a break of RSA alone, and a quantum computer, would do
// to the asset, and what to do about it. The level is WARN only when the
// operator can replace the asset now and the replacement clears the warning;
// what cannot be replaced yet or is not the operator's is INFO.
func Classify(a Asset) Finding {
	name := "crypto-" + a.Source
	where := a.Where
	if a.Bits > 0 {
		where += fmt.Sprintf(" (%s %d, %s)", a.Algo, a.Bits, a.Kind)
	} else {
		where += fmt.Sprintf(" (%s, %s)", a.Algo, a.Kind)
	}
	hndl := ""
	if a.Kind != Signature {
		hndl = " This protects data that can be recorded now: harvest now, decrypt later."
	}
	switch {
	case isPostQuantum(a.Algo):
		return Finding{"OK", name, where + ": post-quantum or hybrid; nothing to replace."}
	case isRSA(a.Algo):
		impact := "if RSA alone is broken: broken; against a quantum computer: broken."
		if a.Managed == Remote {
			return Finding{"INFO", name, where + ": " + impact + " Not yours to replace: ask the owner of the key to move to ed25519." + hndl}
		}
		if a.Managed == Vendor {
			return Finding{"INFO", name, where + ": " + impact + " A vendor or OS key: track the vendor's migration; nothing to change here." + hndl}
		}
		if a.Managed == Site {
			return Finding{"INFO", name, where + ": " + impact + " " + siteKey + hndl}
		}
		weak := ""
		if a.Bits > 0 && a.Bits < 2048 {
			weak = " under 2048 bits: weak even with no break."
		}
		switch a.Managed {
		case Agent:
			// A new key in ~/.ssh does not remove this one from the agent, so
			// the line would not clear: INFO, not WARN.
			return Finding{"INFO", name, where + ": " + impact + weak + " The ssh agent holds it and may get it from ~/.ssh, a password manager or the OS keychain: replace it there with an ed25519 key (fixes an RSA-only break). It does not survive a quantum computer: no post-quantum SSH signature key is deployable yet." + hndl}
		case Issued:
			return Finding{"INFO", name, where + ": " + impact + weak + " " + issuedRSA(a) + " It does not survive a quantum computer: no post-quantum certificate is in general use yet." + hndl}
		}
		return Finding{"WARN", name, where + ": " + impact + weak + " " + replaceRSA(a) + hndl}
	case isEllipticCurve(a.Algo):
		impact := "if RSA alone is broken: holds; against a quantum computer: broken. "
		switch a.Managed {
		case Remote:
			return Finding{"INFO", name, where + ": " + impact + "Not yours to replace; the owner of the key moves when their tools offer a post-quantum form." + hndl}
		case Vendor:
			return Finding{"INFO", name, where + ": " + impact + "A vendor or OS key: track the vendor's migration; nothing to change here." + hndl}
		case Site:
			return Finding{"INFO", name, where + ": " + impact + siteKey + hndl}
		case Issued:
			p256 := ""
			if a.Algo == "ECDSA" && a.Bits == 256 {
				p256 = " On P-256: if it serves TLS, ask the issuer for P-384 next time (CNSA 1.0); Chrome asks servers to move off P-256."
			}
			return Finding{"INFO", name, where + ": " + impact + "No post-quantum certificate is in general use yet; keep it and track the issuer." + p256 + hndl}
		}
		return Finding{"INFO", name, where + ": " + impact + noPQYet(a) + hndl}
	default:
		return Finding{"INFO", name, where + ": algorithm not classified; review by hand." + hndl}
	}
}

func replaceRSA(a Asset) string {
	switch {
	case a.Source == "gpg-key" && a.Kind == Encryption:
		return "Replace with a cv25519 encryption subkey (fixes an RSA-only break). It does not survive a quantum computer: no post-quantum GnuPG key is deployable yet."
	case a.Source == "gpg-key":
		return "Replace with an ed25519 signing key (fixes an RSA-only break). It does not survive a quantum computer: no post-quantum signature key is deployable in GnuPG yet."
	default:
		return "Replace with `ssh-keygen -t ed25519` (fixes an RSA-only break). It does not survive a quantum computer: no post-quantum SSH signature key is deployable yet."
	}
}

// issuedRSA is the replacement for an RSA certificate a CA issued. The curve is
// P-384 (CNSA 1.0), not P-256: Chrome intends to stop trusting P-256 CA keys
// and asks site operators to move server keys off P-256 (baseline policies
// chrome-p256-ca-distrust and cnsa-1.0). The replacement must still do the
// certificate's job, and both ends must support it, so RSA of 3072 bits or
// more stays the fallback.
func issuedRSA(a Asset) string {
	if a.Kind == Signature {
		return "Its issuer decides the key type: if the issuer allows and everything that checks it supports ECDSA, get an ECDSA P-384 certificate instead (fixes an RSA-only break; CNSA 1.0, and not P-256, which Chrome asks servers to move off); otherwise keep RSA at 3072 bits or more (CNSA 1.0)."
	}
	return "Its issuer decides the key type: if the issuer allows, get a P-384 certificate for the same use: ECDSA for a TLS server, when every client that connects supports it; ECDH key agreement for data others encrypt to you, when every sender and the program that decrypts support it. Otherwise keep RSA at 3072 bits or more (CNSA 1.0). P-384 fixes an RSA-only break; not P-256, which Chrome asks servers to move off."
}

func noPQYet(a Asset) string {
	if a.Source == "gpg-key" && a.Kind == Encryption {
		return "Add an ECC+Kyber encryption subkey where GnuPG offers it (see the crypto-tool-gnupg line); recipients need a GnuPG or LibrePGP that reads it."
	}
	if a.Kind == Signature {
		return "No post-quantum replacement for this signature is deployable yet; keep it and track the tool."
	}
	return "A hybrid post-quantum key exchange is the replacement where the tool offers one; otherwise track the tool."
}
