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
fpr:::::::::0123456789ABCDEF0123456789ABCDEFAAAA1111BBBB2222:
uid:u::::1500000000::H1::Owner Name <owner@example.com>::::::::::0:
sub:u:4096:1:CCCC3333DDDD4444:1500000000::::::e::::::23:
sub:r:4096:1:EEEE5555FFFF6666:1400000000::::::e::::::23:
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
}

func TestCollectGPGWithoutAKeyring(t *testing.T) {
	m := gpgMachine()
	m.KeyringErr = host.ErrNotFound
	if f := find(CollectGPG(context.Background(), m), "crypto-gpg", "no GnuPG keyring"); f == nil || f.Level != "INFO" {
		t.Errorf("a machine without GnuPG is not INFO")
	}
}
