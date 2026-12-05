package doctor

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

func TestRSABitsPublicMagnitude(t *testing.T) {
	for _, tc := range []struct {
		magnitude []byte
		bits      int
	}{
		{[]byte{0x7f}, 7},
		{nil, 0},
	} {
		blob := append(sshString([]byte("ssh-rsa")), sshString([]byte{3})...)
		blob = append(blob, sshString(tc.magnitude)...)
		if bits := rsaBits(blob); bits != tc.bits {
			t.Errorf("magnitude %x: got %d bits, want %d", tc.magnitude, bits, tc.bits)
		}
	}
}

func TestIsKnownFileRecognizesConfigAndHistory(t *testing.T) {
	for _, name := range []string{"config.local", "known_hosts.backup"} {
		if !isKnownFile(name) {
			t.Errorf("%q is configuration or history, not a key candidate", name)
		}
	}
}

func TestCountFindingAtReadLimitWithoutRSA(t *testing.T) {
	const file = "/fixture/list"
	const line = "ssh-ed25519 Zml4dHVyZQ==\n"
	m := &fake.Inspector{Files: map[string]string{file: line + strings.Repeat(" ", host.MaxHead-len(line))}}
	f := countFinding(m, file, "ssh-authorized", Remote, "fixture")
	if !strings.Contains(f.Detail, "0 RSA and 1 other") || !strings.Contains(f.Detail, "Only the first") {
		t.Errorf("want the non-RSA count and the read-limit notice: %s", f.Detail)
	}
	if strings.Contains(f.Detail, "ask the owner") {
		t.Errorf("got RSA replacement advice for a non-RSA inventory: %s", f.Detail)
	}
}

func TestKexFindingWithNoDefaultAlgorithms(t *testing.T) {
	f := kexFinding(sshKex{defaults: []string{}, supported: []string{"mlkem768x25519-sha256"}})
	if f.Level != "INFO" || !strings.Contains(f.Detail, "not by default") {
		t.Fatalf("a supported hybrid with no first default: %+v", f)
	}
}
