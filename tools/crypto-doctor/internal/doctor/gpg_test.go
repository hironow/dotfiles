package doctor

import (
	"context"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

// One own key (RSA 4096 certify+sign, RSA encryption subkey, a revoked RSA
// subkey), two RSA keys of other people and one ed25519 key of another person.
const keyring = `tru::1:1700000000:0:3:1:5
pub:u:4096:1:AAAA1111BBBB2222:1500000000:::u:::scESC::::::23::0:
fpr:::::::::0123456789ABCDEF01234567AAAA1111BBBB2222:
uid:u::::1500000000::H1::Owner Name <owner@example.com>::::::::::0:
sub:u:4096:1:CCCC3333DDDD4444:1500000000::::::e::::::23:
fpr:::::::::89ABCDEF0123456789ABCDEFCCCC3333DDDD4444:
sub:r:4096:1:EEEE5555FFFF6666:1400000000::::::e::::::23:
fpr:::::::::456789ABCDEF0123456789ABEEEE5555FFFF6666:
pub:-:2048:1:1111222233334444:1500000000:::-:::scESC::::::23::0:
uid:-::::1500000000::H2::Other One <one@example.com>::::::::::0:
pub:-:3072:1:5555666677778888:1500000000:::-:::scESC::::::23::0:
uid:-::::1500000000::H3::Other Two <two@example.com>::::::::::0:
pub:-:255:22:9999AAAABBBBCCCC:1500000000:::-:::scESC::::::23::0:
uid:-::::1500000000::H4::Other Three <three@example.com>::::::::::0:
`

func gpgMachine() *fake.Inspector {
	return &fake.Inspector{
		OS: "linux", HomeDir: "/home/u", Keyring: keyring,
		Cmds: map[host.Cmd]string{host.GitSigningKey: "AAAA1111BBBB2222", host.GitGPGSign: "true"},
	}
}

func TestCollectGPGOwnKeys(t *testing.T) {
	fs := CollectGPG(context.Background(), gpgMachine())
	if f := find(fs, "crypto-gpg-key", "key 0xAAAA1111BBBB2222 (RSA 4096, signature)"); f == nil || f.Level != "WARN" {
		t.Errorf("own RSA signing key not WARN: %+v", fs)
	}
	f := find(fs, "crypto-gpg-key", "key 0xCCCC3333DDDD4444 (RSA 4096, encryption)")
	if f == nil || f.Level != "WARN" || !strings.Contains(f.Detail, "harvest now") {
		t.Errorf("own RSA encryption subkey not WARN with the harvest-now note: %+v", fs)
	}
	if find(fs, "crypto-gpg-key", "key 0xAAAA1111BBBB2222 (RSA 4096, encryption)") != nil {
		t.Errorf("the primary key was reported as an encryption key: its capital E only says that a subkey encrypts: %+v", fs)
	}
	if find(fs, "crypto-gpg-key", "EEEE5555FFFF6666") != nil {
		t.Errorf("a revoked subkey was reported: %+v", fs)
	}
}

func TestCollectGPGOtherKeysAreCounted(t *testing.T) {
	fs := CollectGPG(context.Background(), gpgMachine())
	f := find(fs, "crypto-gpg-other", "2 RSA and 1 other")
	if f == nil || f.Level != "INFO" {
		t.Errorf("keys of other people are not counted as INFO: %+v", fs)
	}
	if find(fs, "crypto-gpg-key", "1111222233334444") != nil {
		t.Errorf("another person's key was reported as one's own: %+v", fs)
	}
}

func TestCollectGPGFindsTheSigningKeyByEmail(t *testing.T) {
	m := gpgMachine()
	m.Cmds[host.GitSigningKey] = "owner@example.com"
	if find(CollectGPG(context.Background(), m), "crypto-gpg-key", "0xAAAA1111BBBB2222") == nil {
		t.Errorf("the signing key is not found by its e-mail address")
	}
}

// The answers are those of GnuPG 2.5 (gpg -bsau <spec>).
func TestCollectGPGFindsTheSigningKeyByEachSpecOfGPG(t *testing.T) {
	const fpr = "0123456789ABCDEF01234567AAAA1111BBBB2222"
	cases := []struct {
		name, spec string
		found      bool
	}{
		{"fingerprint", fpr, true},
		{"fingerprint in lower case", strings.ToLower(fpr), true},
		{"fingerprint with 0x", "0x" + fpr, true},
		{"fingerprint with !", fpr + "!", true},
		{"fingerprint of a subkey", "89ABCDEF0123456789ABCDEFCCCC3333DDDD4444", true},
		{"fingerprint as gpg prints it", "0123 4567 89AB CDEF 0123  4567 AAAA 1111 BBBB 2222", true},
		{"fingerprint of a revoked subkey, which gpg replaces", "456789ABCDEF0123456789ABEEEE5555FFFF6666", true},
		{"key id of a revoked subkey, which gpg replaces", "EEEE5555FFFF6666", true},
		{"key id with !", "AAAA1111BBBB2222!", true},
		{"short key id with 0x and !", "0xBBBB2222!", true},
		{"another fingerprint with the same key id", "1" + fpr[1:], false},
		{"half a fingerprint", fpr[20:], false},
		{"12 digits of a key id with !", "1111BBBB2222!", false},
		{"12 digits of a key id", "1111BBBB2222", false},
		{"mail address with !, which is a user id", "owner@example.com!", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m := gpgMachine()
			m.Cmds[host.GitSigningKey] = c.spec
			fs := CollectGPG(context.Background(), m)
			level, text := "WARN", "key 0xAAAA1111BBBB2222 (RSA 4096, signature)"
			if !c.found {
				level, text = "INFO", "the signing key is not assessed"
			}
			if f := find(fs, "crypto-gpg-key", text); f == nil || f.Level != level {
				t.Errorf("no %s %q: %+v", level, text, fs)
			}
		})
	}
}

func TestCollectGPGSigningWithSSH(t *testing.T) {
	m := gpgMachine()
	m.Cmds[host.GitGPGFormat] = "ssh"
	fs := CollectGPG(context.Background(), m)
	if f := find(fs, "crypto-gpg-sign", "SSH key"); f == nil || f.Level != "INFO" {
		t.Errorf("signing with an SSH key not reported: %+v", fs)
	}
	if find(fs, "crypto-gpg-key", "0xAAAA1111BBBB2222") != nil {
		t.Errorf("the GnuPG key was reported as the signing key though git signs with SSH: %+v", fs)
	}
	m.Cmds[host.GitSigningKey] = "CCCC3333DDDD4444!"
	if f := find(CollectGPG(context.Background(), m), "crypto-gpg-key", ""); f != nil {
		t.Errorf("a GnuPG key was assessed though git signs with SSH: %s", f)
	}
}

func TestCollectGPGWithoutAKeyring(t *testing.T) {
	m := gpgMachine()
	m.KeyringErr = host.ErrNotFound
	if f := find(CollectGPG(context.Background(), m), "crypto-gpg", "no GnuPG keyring"); f == nil || f.Level != "INFO" {
		t.Errorf("a machine without GnuPG is not INFO")
	}
}

func TestCollectGPGSaysWhenTheSigningKeyHasExpired(t *testing.T) {
	for _, spec := range []string{"AAAA1111BBBB2222", "0123456789ABCDEF01234567AAAA1111BBBB2222", "owner@example.com"} {
		m := gpgMachine()
		m.Keyring = strings.NewReplacer("pub:u:4096", "pub:e:4096", "sub:u:4096", "sub:e:4096").Replace(keyring)
		m.Cmds[host.GitSigningKey] = spec
		fs := CollectGPG(context.Background(), m)
		if f := find(fs, "crypto-gpg-key", "not assessed"); f == nil || f.Level != "INFO" {
			t.Errorf("no INFO about the expired signing key %s: %+v", spec, fs)
		}
	}
}

// With a ! gpg signs with that key or not at all, so no other key of the
// keyring may stand in for it. The answers are those of GnuPG 2.5.
func TestCollectGPGWithAnExactSigningKey(t *testing.T) {
	const ring = `pub:u:4096:1:1234567800000A01:1500000000:::u:::cESCA::::::23::0:
fpr:::::::::0000000000000000000000001234567800000A01:
uid:u::::1500000000::H1::Owner Name <owner@example.com>::::::::::0:
sub:u:4096:1:1234567800000A02:1500000000::::::s::::::23:
fpr:::::::::0000000000000000000000001234567800000A02:
sub:u:255:22:1234567800000A03:1500000000::::::s::::::23:
fpr:::::::::0000000000000000000000001234567800000A03:
sub:u:4096:1:1234567800000A04:1500000000::::::e::::::23:
fpr:::::::::0000000000000000000000001234567800000A04:
sub:u:4096:1:1234567800000A05:1500000000::::::a::::::23:
fpr:::::::::0000000000000000000000001234567800000A05:
sub:e:4096:1:1234567800000A06:1500000000::::::s::::::23:
fpr:::::::::0000000000000000000000001234567800000A06:
sub:r:4096:1:1234567800000A07:1500000000::::::s::::::23:
fpr:::::::::0000000000000000000000001234567800000A07:
pub:e:4096:1:1234567800000B01:1500000000:::u:::sc::::::23::0:
fpr:::::::::0000000000000000000000001234567800000B01:
`
	const cannot = "names with a ! cannot sign"
	cases := []struct{ name, id, level, text string }{
		{"an RSA signing subkey", "1234567800000A02", "WARN", "key 0x1234567800000A02 (RSA 4096, signature)"},
		{"an ed25519 signing subkey", "1234567800000A03", "INFO", "key 0x1234567800000A03 (EdDSA 255, signature)"},
		{"a primary key that only certifies", "1234567800000A01", "INFO", cannot},
		{"an encryption subkey", "1234567800000A04", "INFO", cannot},
		{"an authentication subkey", "1234567800000A05", "INFO", cannot},
		{"an expired subkey", "1234567800000A06", "INFO", cannot},
		{"a revoked subkey", "1234567800000A07", "INFO", cannot},
		{"a key that has expired as a whole", "1234567800000B01", "INFO", cannot},
		{"a key that is not there", "1234567800000C01", "INFO", "no matching public key"},
	}
	for _, c := range cases {
		for _, spec := range []string{c.id + "!", "0x" + c.id[8:] + "!", strings.Repeat("0", 24) + c.id + "!"} {
			t.Run(c.name+" "+spec, func(t *testing.T) {
				m := gpgMachine()
				m.Keyring, m.Cmds[host.GitSigningKey] = ring, spec
				var got []Finding
				for _, f := range CollectGPG(context.Background(), m) {
					if f.Name == "crypto-gpg-key" {
						got = append(got, f)
					}
				}
				if len(got) != 1 || got[0].Level != c.level || !strings.Contains(got[0].Detail, c.text) {
					t.Errorf("want only %s %q, got %+v", c.level, c.text, got)
				}
			})
		}
	}
}
