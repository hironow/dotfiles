package doctor

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

func TestCollectTLS(t *testing.T) {
	p := &fake.Prober{Results: map[string]host.TLSResult{
		"pq.example":  {Version: "TLS 1.3", Group: "X25519MLKEM768", LeafKey: "ECDSA P-256"},
		"old.example": {Version: "TLS 1.3", Group: "X25519", LeafKey: "RSA 2048"},
	}, Errs: map[string]error{"down.example": errors.New("dial tcp: connection refused")}}
	fs := CollectTLS(context.Background(), p, []string{"pq.example", "old.example", "down.example"}, Embedded(), Vendor)
	if f := find(fs, "crypto-tls", "pq.example"); f == nil || f.Level != "OK" {
		t.Errorf("a hybrid key exchange is not OK: %+v", fs)
	}
	if f := find(fs, "crypto-tls", "old.example"); f == nil || f.Level != "INFO" {
		t.Errorf("a classical key exchange of a server is not INFO: %+v", fs)
	}
	if f := find(fs, "crypto-tls-cert", "old.example (RSA 2048"); f == nil || f.Level != "INFO" {
		t.Errorf("an RSA server certificate is not INFO: %+v", fs)
	}
	if f := find(fs, "crypto-tls", "down.example"); f == nil || f.Level != "INFO" {
		t.Errorf("an unreachable host is not INFO: %+v", fs)
	}
	if len(p.Asked) != 3 {
		t.Errorf("asked %v", p.Asked)
	}
}

func TestTheChainNamesEveryCAAndAP256OneAgainstChromesDate(t *testing.T) {
	b := Embedded()
	chrome, _ := b.Policy("chrome-p256-ca-distrust")
	p := &fake.Prober{Results: map[string]host.TLSResult{
		"p256.example": {Version: "TLS 1.3", Group: "X25519MLKEM768", LeafKey: "ECDSA P-256", CAs: []host.ChainCA{
			{Name: "Example ECC DV CA", Key: "ECDSA P-256"},
			{Name: "Example ECC Root", Key: "ECDSA P-384"},
		}},
		"rsa.example": {Version: "TLS 1.3", Group: "X25519", LeafKey: "RSA 2048", CAs: []host.ChainCA{
			{Name: "Example RSA CA", Key: "RSA 2048"},
			{Name: "Example RSA Root", Key: "RSA 4096"},
		}},
		"nochain.example": {Version: "TLS 1.3", Group: "X25519", LeafKey: "ECDSA P-384"},
	}}
	fs := CollectTLS(context.Background(), p, []string{"p256.example", "rsa.example", "nochain.example"}, b, Vendor)

	f := find(fs, "crypto-tls-chain", "p256.example")
	if f == nil || f.Level != "INFO" {
		t.Fatalf("a chain with a P-256 CA is not INFO: %+v", fs)
	}
	for _, want := range []string{"Example ECC DV CA (ECDSA P-256)", "Example ECC Root (ECDSA P-384)", "2027-03-15", chrome.Source, "owner"} {
		if !strings.Contains(f.Detail, want) {
			t.Errorf("the P-256 chain line lacks %q: %s", want, f.Detail)
		}
	}
	f = find(fs, "crypto-tls-chain", "rsa.example")
	if f == nil || f.Level != "INFO" {
		t.Fatalf("a chain with no P-256 CA is not INFO: %+v", fs)
	}
	for _, want := range []string{"Example RSA CA (RSA 2048)", "Example RSA Root (RSA 4096)", "No CA key in it is ECDSA P-256"} {
		if !strings.Contains(f.Detail, want) {
			t.Errorf("the chain line lacks %q: %s", want, f.Detail)
		}
	}
	if strings.Contains(f.Detail, "stop trusting") {
		t.Errorf("a chain with no P-256 CA is said to lose Chrome's trust: %s", f.Detail)
	}
	if f := find(fs, "crypto-tls-chain", "nochain.example"); f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "not known") {
		t.Errorf("an unknown chain is not said to be unknown: %+v", fs)
	}
	if f := find(fs, "crypto-tls-cert", "p256.example"); f == nil || !strings.Contains(f.Detail, "move server keys off P-256") {
		t.Errorf("a P-256 server key does not carry Chrome's advice: %+v", fs)
	}
	if f := find(fs, "crypto-tls-cert", "nochain.example"); f == nil || strings.Contains(f.Detail, "move server keys off P-256") {
		t.Errorf("a P-384 server key is asked to move off P-256: %+v", fs)
	}
}

func TestRunProbesOnlyWhenAsked(t *testing.T) {
	m := machine(t)
	if f := find(Run(context.Background(), m, nil, Embedded().Checked), "crypto-tls", ""); f != nil {
		t.Errorf("TLS was probed without --probe: %+v", f)
	}
	p := &fake.Prober{Results: map[string]host.TLSResult{}}
	Run(context.Background(), m, p, Embedded().Checked)
	if len(p.Asked) == 0 {
		t.Errorf("--probe asked no host")
	}
}
