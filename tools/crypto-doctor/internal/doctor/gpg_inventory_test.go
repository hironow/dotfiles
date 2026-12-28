package doctor

import (
	"context"
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

func TestGPGSigningStatus(t *testing.T) {
	for _, tc := range []struct {
		name, sign, spec string
		active, missing  bool
	}{
		{"matched eight-character suffix", "true", "BBBB2222", true, false},
		{"configured but missing", "true", "99990000", true, true},
		{"not configured", "false", "", false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := gpgMachine()
			m.Cmds[host.GitSigningKey], m.Cmds[host.GitGPGSign] = tc.spec, tc.sign
			fs := CollectGPG(context.Background(), m)
			if reported := find(fs, "crypto-gpg-sign", "commit.gpgsign=true") != nil; reported != tc.active {
				t.Errorf("active signing reported = %t, want %t", reported, tc.active)
			}
			if missing := find(fs, "crypto-gpg-key", "no matching public key") != nil; missing != tc.missing {
				t.Errorf("missing key reported = %t, want %t", missing, tc.missing)
			}
		})
	}
}

func TestGPGMinimumGroupRecords(t *testing.T) {
	const primary = "pub:u:255:22:AAAA1111:::::::s"
	const subkey = "sub:u:255:18:BBBB2222:::::::e"
	const uid = "uid:::::::::Fixture"
	gs := groups(primary + "\n" + subkey + "\n" + uid)
	if len(gs) != 1 || gs[0].id != "AAAA1111" || len(gs[0].keys) != 2 || gs[0].keys[1].keyID != "BBBB2222" || !slices.Equal(gs[0].uids, []string{"Fixture"}) {
		t.Fatalf("want one primary with its subkey and identity, got %+v", gs)
	}
	for _, record := range []string{subkey, uid} {
		if gs := groups(record); len(gs) != 0 {
			t.Errorf("a record without a primary created a group: %+v", gs)
		}
	}
	if gs := groups(primary + "\nfpr:::::::::F1\nsub:u\nfpr:::::::::F2"); len(gs) != 1 || len(gs[0].keys) != 1 || gs[0].keys[0].fpr != "F1" {
		t.Errorf("the fingerprint after a subkey record without fields went to the key before it: %+v", gs)
	}
	if gs := groups(primary + "\nuid::::::::"); len(gs) != 1 || len(gs[0].uids) != 0 {
		t.Fatalf("an identity record without a name field added an identity: %+v", gs)
	}
}

func TestGPGAuthenticationCapabilityIsASignatureUse(t *testing.T) {
	if got := kindsOf("aEz"); !slices.Equal(got, []Kind{Signature}) {
		t.Fatalf("authentication with no local encryption capability: got %v", got)
	}
}
