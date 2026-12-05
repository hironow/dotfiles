package doctor

import (
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

func TestCollectTLSSiteAdvice(t *testing.T) {
	const site = "fixture.invalid:8443"
	p := &fake.Prober{Results: map[string]host.TLSResult{
		site: {Version: "TLS 1.3", Group: "X25519", LeafKey: "ECDSA P-384"},
	}}
	fs := CollectTLS(t.Context(), p, []string{site}, Baseline{}, Site)
	if f := find(fs, "crypto-tls-cert", "if RSA alone is broken: holds"); f == nil {
		t.Errorf("missing elliptic-curve assessment for the certificate: %+v", fs)
	}
	if f := find(fs, "crypto-tls", "Whoever runs the server"); f == nil {
		t.Errorf("key exchange advice should not assume who runs the server: %+v", fs)
	}
}
