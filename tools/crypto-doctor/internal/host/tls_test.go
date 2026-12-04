package host

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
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

// issue makes a certificate for key, signed by parent (self-signed when parent is nil).
func issue(t *testing.T, subject pkix.Name, key *ecdsa.PrivateKey, parent *x509.Certificate, parentKey *ecdsa.PrivateKey, ca bool) *x509.Certificate {
	t.Helper()
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               subject,
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(time.Hour),
		BasicConstraintsValid: true,
		IsCA:                  ca,
	}
	if ca {
		tmpl.KeyUsage = x509.KeyUsageCertSign
	} else {
		tmpl.KeyUsage = x509.KeyUsageDigitalSignature
		tmpl.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		tmpl.DNSNames = []string{"example.com"}
	}
	if parent == nil {
		parent, parentKey = tmpl, key
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, parent, key.Public(), parentKey)
	if err != nil {
		t.Fatal(err)
	}
	c, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func ecKey(t *testing.T, curve elliptic.Curve) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(curve, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func TestTLSProberReportsEveryCAOfTheVerifiedChainInOrder(t *testing.T) {
	rootKey, interKey, leafKey := ecKey(t, elliptic.P384()), ecKey(t, elliptic.P256()), ecKey(t, elliptic.P256())
	root := issue(t, pkix.Name{CommonName: "Test P-384 Root"}, rootKey, nil, nil, true)
	inter := issue(t, pkix.Name{Organization: []string{"Test Intermediate Org"}}, interKey, root, rootKey, true)
	leaf := issue(t, pkix.Name{CommonName: "example.com"}, leafKey, inter, interKey, false)

	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{{
		Certificate: [][]byte{leaf.Raw, inter.Raw},
		PrivateKey:  leafKey,
	}}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		_ = c.(*tls.Conn).Handshake()
	}()
	host, port, _ := net.SplitHostPort(ln.Addr().String())
	roots := x509.NewCertPool()
	roots.AddCert(root)
	r, err := TLSProber{Roots: roots, Port: port, Dial: host}.Probe(context.Background(), "example.com")
	if err != nil {
		t.Fatal(err)
	}
	want := []ChainCA{
		{Name: "Test Intermediate Org", Key: "ECDSA P-256"},
		{Name: "Test P-384 Root", Key: "ECDSA P-384"},
	}
	if len(r.CAs) != len(want) {
		t.Fatalf("CAs = %+v, want %+v", r.CAs, want)
	}
	for i := range want {
		if r.CAs[i] != want[i] {
			t.Errorf("CA %d = %+v, want %+v", i, r.CAs[i], want[i])
		}
	}
	if r.LeafKey != "ECDSA P-256" {
		t.Errorf("leaf key = %q", r.LeafKey)
	}
}

func TestACAWithNoNameIsStillListed(t *testing.T) {
	if got := caName(&x509.Certificate{}); got != "unnamed CA" {
		t.Errorf("caName of a nameless CA = %q", got)
	}
}

func TestTLSProberTakesThePortFromTheTarget(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the prober sent a request")
	}))
	defer srv.Close()
	u, _ := url.Parse(srv.URL)
	addr, port, _ := net.SplitHostPort(u.Host)
	roots := x509.NewCertPool()
	roots.AddCert(srv.Certificate())
	// No Port on the prober: the port comes from the target, and the server
	// name is the target without it (the test certificate is for example.com).
	if _, err := (TLSProber{Roots: roots, Dial: addr}).Probe(context.Background(), "example.com:"+port); err != nil {
		t.Fatalf("a target with a port did not reach that port as example.com: %v", err)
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
