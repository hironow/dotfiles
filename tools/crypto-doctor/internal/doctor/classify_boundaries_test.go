package doctor

import (
	"strings"
	"testing"
)

func TestClassifyRSAWeakSizeNotice(t *testing.T) {
	for _, tc := range []struct {
		bits int
		weak bool
	}{{0, false}, {2047, true}, {2048, false}} {
		f := Classify(Asset{Source: "gpg-key", Algo: "RSA", Bits: tc.bits, Kind: Signature, Managed: Self})
		if got := strings.Contains(f.Detail, "under 2048 bits"); got != tc.weak {
			t.Errorf("%d bits: weak size notice = %t, want %t", tc.bits, got, tc.weak)
		}
	}
}

func TestClassifyGnuPGSigningAdvice(t *testing.T) {
	for _, tc := range []struct{ algo, advice string }{
		{"RSA", "ed25519 signing key"},
		{"Ed25519", "No post-quantum replacement for this signature"},
	} {
		f := Classify(Asset{Source: "gpg-key", Algo: tc.algo, Kind: Signature, Managed: Self})
		if !strings.Contains(f.Detail, tc.advice) {
			t.Errorf("%s signing advice: want %q, got %s", tc.algo, tc.advice, f.Detail)
		}
	}
}
