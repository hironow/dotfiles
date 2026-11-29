package doctor

import (
	"strings"
	"testing"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name  string
		asset Asset
		level string
		parts []string
	}{
		{
			"own RSA 3072 signature key is replaceable now",
			Asset{Source: "ssh-key", Where: "~/.ssh/id_rsa.pub", Algo: "RSA", Bits: 3072, Kind: Signature, Managed: Self},
			"WARN",
			[]string{"if RSA alone is broken: broken", "against a quantum computer: broken", "ed25519", "no post-quantum"},
		},
		{
			"own RSA 1024 is weak even without a break",
			Asset{Source: "ssh-key", Where: "~/.ssh/old.pub", Algo: "RSA", Bits: 1024, Kind: Signature, Managed: Self},
			"WARN",
			[]string{"under 2048 bits"},
		},
		{
			"own RSA encryption key is harvest-now exposure",
			Asset{Source: "gpg-key", Where: "key 0xAAAA1111", Algo: "RSA", Bits: 4096, Kind: Encryption, Managed: Self},
			"WARN",
			[]string{"harvest now, decrypt later", "cv25519"},
		},
		{
			"RSA keys of others cannot be replaced by us",
			Asset{Source: "ssh-authorized", Where: "~/.ssh/authorized_keys", Algo: "RSA", Kind: Signature, Managed: Remote},
			"INFO",
			[]string{"owner of the key"},
		},
		{
			"vendor RSA key is tracked, not warned",
			Asset{Source: "ssh-host", Where: "~/.ssh/known_hosts", Algo: "RSA", Kind: Signature, Managed: Vendor},
			"INFO",
			[]string{"vendor"},
		},
		{
			"own Ed25519 holds classically, falls to a quantum computer",
			Asset{Source: "ssh-key", Where: "~/.ssh/id_ed25519.pub", Algo: "Ed25519", Kind: Signature, Managed: Self},
			"INFO",
			[]string{"if RSA alone is broken: holds", "against a quantum computer: broken"},
		},
		{
			"own ECDH encryption is harvest-now exposure but nothing to switch to yet",
			Asset{Source: "gpg-key", Where: "key 0xBBBB2222", Algo: "ECDH", Kind: Encryption, Managed: Self},
			"INFO",
			[]string{"harvest now, decrypt later"},
		},
		{
			"an ECC key of a vendor is tracked, not kept by us",
			Asset{Source: "tls-cert", Where: "example.com", Algo: "ECDSA", Kind: Signature, Managed: Vendor},
			"INFO",
			[]string{"if RSA alone is broken: holds", "against a quantum computer: broken", "vendor"},
		},
		{
			"an own ECDH GnuPG encryption key gets a Kyber subkey",
			Asset{Source: "gpg-key", Where: "key 0xBBBB2222", Algo: "ECDH", Kind: Encryption, Managed: Self},
			"INFO",
			[]string{"ECC+Kyber", "crypto-tool-gnupg"},
		},
		{
			"a hybrid key exchange is fine",
			Asset{Source: "ssh-kex", Where: "ssh -Q kex", Algo: "mlkem768x25519-sha256", Kind: KeyExchange, Managed: Self},
			"OK",
			[]string{"post-quantum"},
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
			if strings.HasPrefix(got.Name, "crypto-") == false {
				t.Errorf("name %q lacks the crypto- prefix", got.Name)
			}
		})
	}
}
