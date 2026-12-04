package doctor

import (
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name   string
		asset  Asset
		level  string
		parts  []string
		absent []string
	}{
		{
			"an issued RSA signing certificate moves to ECDSA P-384, not P-256",
			Asset{Source: "cert", Where: `CurrentUser\My certificate AB12CD34`, Algo: "RSA", Bits: 2048, Kind: Signature, Managed: Issued},
			"INFO",
			[]string{"ECDSA P-384", "CNSA 1.0", "not P-256", "Chrome", "3072 bits or more"},
			[]string{"get an ECDSA P-256"},
		},
		{
			"an issued RSA encryption certificate gets a replacement that still encrypts",
			Asset{Source: "cert", Where: `CurrentUser\My certificate AB12CD34`, Algo: "RSA", Bits: 2048, Kind: Encryption, Managed: Issued},
			"INFO",
			[]string{"P-384", "ECDSA for a TLS server", "ECDH key agreement", "every sender", "3072 bits or more", "not P-256"},
			[]string{"get an ECDSA P-256"},
		},
		{
			"an issued ECDSA P-256 certificate is asked to move off P-256",
			Asset{Source: "cert", Where: `CurrentUser\My certificate AB12CD34`, Algo: "ECDSA", Bits: 256, Kind: Signature, Managed: Issued},
			"INFO",
			[]string{"P-384", "move off P-256"},
			nil,
		},
		{
			"an issued ECDSA P-384 certificate is not asked to move",
			Asset{Source: "cert", Where: `CurrentUser\My certificate AB12CD34`, Algo: "ECDSA", Bits: 384, Kind: Signature, Managed: Issued},
			"INFO",
			nil,
			[]string{"move off P-256"},
		},
		{
			"own RSA 3072 signature key is replaceable now",
			Asset{Source: "ssh-key", Where: "~/.ssh/id_rsa.pub", Algo: "RSA", Bits: 3072, Kind: Signature, Managed: Self},
			"WARN",
			[]string{"if RSA alone is broken: broken", "against a quantum computer: broken", "ed25519", "no post-quantum"},
			nil,
		},
		{
			"own RSA 1024 is weak even without a break",
			Asset{Source: "ssh-key", Where: "~/.ssh/old.pub", Algo: "RSA", Bits: 1024, Kind: Signature, Managed: Self},
			"WARN",
			[]string{"under 2048 bits"},
			nil,
		},
		{
			"own RSA encryption key is harvest-now exposure",
			Asset{Source: "gpg-key", Where: "key 0xAAAA1111", Algo: "RSA", Bits: 4096, Kind: Encryption, Managed: Self},
			"WARN",
			[]string{"harvest now, decrypt later", "cv25519"},
			nil,
		},
		{
			"RSA keys of others cannot be replaced by us",
			Asset{Source: "ssh-authorized", Where: "~/.ssh/authorized_keys", Algo: "RSA", Kind: Signature, Managed: Remote},
			"INFO",
			[]string{"owner of the key"},
			nil,
		},
		{
			"vendor RSA key is tracked, not warned",
			Asset{Source: "ssh-host", Where: "~/.ssh/known_hosts", Algo: "RSA", Kind: Signature, Managed: Vendor},
			"INFO",
			[]string{"vendor"},
			nil,
		},
		{
			"own Ed25519 holds classically, falls to a quantum computer",
			Asset{Source: "ssh-key", Where: "~/.ssh/id_ed25519.pub", Algo: "Ed25519", Kind: Signature, Managed: Self},
			"INFO",
			[]string{"if RSA alone is broken: holds", "against a quantum computer: broken"},
			nil,
		},
		{
			"own ECDH encryption is harvest-now exposure but nothing to switch to yet",
			Asset{Source: "gpg-key", Where: "key 0xBBBB2222", Algo: "ECDH", Kind: Encryption, Managed: Self},
			"INFO",
			[]string{"harvest now, decrypt later"},
			nil,
		},
		{
			"an ECC key of a vendor is tracked, not kept by us",
			Asset{Source: "tls-cert", Where: "example.com", Algo: "ECDSA", Kind: Signature, Managed: Vendor},
			"INFO",
			[]string{"if RSA alone is broken: holds", "against a quantum computer: broken", "vendor"},
			nil,
		},
		{
			"an own ECDH GnuPG encryption key gets a Kyber subkey",
			Asset{Source: "gpg-key", Where: "key 0xBBBB2222", Algo: "ECDH", Kind: Encryption, Managed: Self},
			"INFO",
			[]string{"ECC+Kyber", "crypto-tool-gnupg"},
			nil,
		},
		{
			"a hybrid key exchange is fine",
			Asset{Source: "ssh-kex", Where: "ssh -Q kex", Algo: "mlkem768x25519-sha256", Kind: KeyExchange, Managed: Self},
			"OK",
			[]string{"post-quantum"},
			nil,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := Classify(c.asset)
			if got.Level != c.level {
				t.Fatalf("level = %s, want %s: %s", got.Level, c.level, got.Detail)
			}
			for _, p := range c.parts {
				if !strings.Contains(got.Detail, p) {
					t.Errorf("detail lacks %q: %s", p, got.Detail)
				}
			}
			for _, p := range c.absent {
				if strings.Contains(got.Detail, p) {
					t.Errorf("detail has %q: %s", p, got.Detail)
				}
			}
			if strings.HasPrefix(got.Name, "crypto-") == false {
				t.Errorf("name %q lacks the crypto- prefix", got.Name)
			}
		})
	}
}
