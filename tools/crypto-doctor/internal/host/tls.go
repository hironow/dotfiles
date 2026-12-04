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

// TLSProber makes one TLS handshake per target and closes the connection: no
// request is sent. A target is a host name, or "name:port". Roots, Port and
// Dial are for tests; nil Roots means the system roots.
type TLSProber struct {
	Roots   *x509.CertPool
	Port    string // the port of a target that names none; "" means 443
	Dial    string // address to dial instead of the host ("" means the host); for tests
	Timeout time.Duration
}

func (p TLSProber) Probe(ctx context.Context, target string) (TLSResult, error) {
	timeout := p.Timeout
	if timeout == 0 {
		timeout = 5 * time.Second
	}
	host, port := target, p.Port
	if h, pt, err := net.SplitHostPort(target); err == nil {
		host, port = h, pt
	}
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
	// The chain this machine verified with its own roots; a browser with
	// another root store can build a different one.
	if len(st.VerifiedChains) > 0 && len(st.VerifiedChains[0]) > 1 {
		for _, c := range st.VerifiedChains[0][1:] {
			r.CAs = append(r.CAs, ChainCA{Name: caName(c), Key: keyName(c.PublicKey)})
		}
	}
	return r, nil
}

// caName is how a CA is named in a line: its common name, else its first
// organization. A CA's name names an organization, not a person.
func caName(c *x509.Certificate) string {
	switch {
	case c.Subject.CommonName != "":
		return c.Subject.CommonName
	case len(c.Subject.Organization) > 0 && c.Subject.Organization[0] != "":
		return c.Subject.Organization[0]
	}
	return "unnamed CA"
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
