package host

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"time"
)

// TLSProber makes one TLS handshake per host on port 443 and closes the
// connection: no request is sent. Roots and Port are for tests; nil Roots
// means the system roots.
type TLSProber struct {
	Roots   *x509.CertPool
	Port    string // "" means 443
	Dial    string // address to dial instead of the host ("" means the host); for tests
	Timeout time.Duration
}

func (p TLSProber) Probe(ctx context.Context, host string) (TLSResult, error) {
	timeout := p.Timeout
	if timeout == 0 {
		timeout = 5 * time.Second
	}
	port := p.Port
	if port == "" {
		port = "443"
	}
	addr := host
	if p.Dial != "" {
		addr = p.Dial
	}
	d := tls.Dialer{
		NetDialer: &net.Dialer{Timeout: timeout},
		// The default key exchange preferences: Go offers X25519MLKEM768 first.
		Config: &tls.Config{ServerName: host, RootCAs: p.Roots, MinVersion: tls.VersionTLS12},
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(addr, port))
	if err != nil {
		return TLSResult{}, err
	}
	defer conn.Close()
	tc, ok := conn.(*tls.Conn)
	if !ok {
		return TLSResult{}, errors.New("not a TLS connection")
	}
	st := tc.ConnectionState()
	r := TLSResult{Version: tls.VersionName(st.Version), Group: st.CurveID.String()}
	if len(st.PeerCertificates) > 0 {
		r.LeafKey = keyName(st.PeerCertificates[0].PublicKey)
	}
	return r, nil
}

func keyName(k any) string {
	switch k := k.(type) {
	case *rsa.PublicKey:
		return fmt.Sprintf("RSA %d", k.N.BitLen())
	case *ecdsa.PublicKey:
		return "ECDSA " + k.Curve.Params().Name
	case ed25519.PublicKey:
		return "Ed25519"
	}
	return fmt.Sprintf("%T", k)
}
