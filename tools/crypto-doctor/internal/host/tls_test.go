package host

import (
	"context"
	"crypto/x509"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestTLSProberReportsTheGroupAndTheLeafKey(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the prober sent a request")
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	host, port, _ := net.SplitHostPort(u.Host)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	r, err := TLSProber{Roots: roots, Port: port, Dial: host}.Probe(context.Background(), "example.com")
	if err != nil {
		t.Fatal(err)
	}
	if r.Group != "X25519MLKEM768" || r.Version != "TLS 1.3" {
		t.Errorf("handshake = %+v, want TLS 1.3 with X25519MLKEM768", r)
	}
	if !strings.HasPrefix(r.LeafKey, "RSA ") && !strings.HasPrefix(r.LeafKey, "ECDSA ") {
		t.Errorf("leaf key = %q", r.LeafKey)
	}
}

func TestTLSProberRefusesAnUntrustedCertificate(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	host, port, _ := net.SplitHostPort(u.Host)
	if _, err := (TLSProber{Roots: x509.NewCertPool(), Port: port, Dial: host}).Probe(context.Background(), "example.com"); err == nil {
		t.Fatal("an untrusted certificate was accepted")
	}
}
