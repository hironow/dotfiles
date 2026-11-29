package doctor

import (
	"context"
	"errors"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

func TestCollectTLS(t *testing.T) {
	p := &fake.Prober{Results: map[string]host.TLSResult{
		"pq.example":  {Version: "TLS 1.3", Group: "X25519MLKEM768", LeafKey: "ECDSA P-256"},
		"old.example": {Version: "TLS 1.3", Group: "X25519", LeafKey: "RSA 2048"},
	}, Errs: map[string]error{"down.example": errors.New("dial tcp: connection refused")}}
	fs := CollectTLS(context.Background(), p, []string{"pq.example", "old.example", "down.example"})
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
