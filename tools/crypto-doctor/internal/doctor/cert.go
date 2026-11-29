package doctor

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // G505: the Windows thumbprint is SHA-1 by definition; nothing is signed with it.
	"crypto/x509"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

const personalStore = `the Windows certificate store CurrentUser\My`

// CollectCerts reads the Windows certificate store CurrentUser\My; read says
// whether the store was read, for the coverage line. A certificate is named
// by the start of its thumbprint, never by its subject, which names a person.
func CollectCerts(in host.Inspector, now time.Time) (fs []Finding, read bool) {
	if in.GOOS() != "windows" {
		return nil, false
	}
	const name = "crypto-cert"
	ders, err := in.PersonalCertificates()
	switch {
	case errors.Is(err, host.ErrNotFound):
		return []Finding{{"INFO", name, personalStore + " does not exist: no certificate to assess."}}, true
	case err != nil:
		return []Finding{{"INFO", name, personalStore + " could not be read (" + reason(err) + "); not assessed."}}, false
	case len(ders) == 0:
		return []Finding{{"INFO", name, personalStore + " holds no certificate."}}, true
	}
	for _, der := range ders {
		fs = append(fs, certFinding(der, now))
	}
	return fs, true
}

func certFinding(der []byte, now time.Time) Finding {
	where := `CurrentUser\My certificate ` + thumbprint(der)
	c, err := x509.ParseCertificate(der)
	if err != nil {
		return Finding{"INFO", "crypto-cert", where + ": does not parse; not assessed."}
	}
	algo, bits := certKey(c)
	return Classify(Asset{Source: "cert", Where: where + ", " + expiry(c, now), Algo: algo, Bits: bits, Kind: certKind(c), Managed: Issued})
}

// thumbprint is the first 4 bytes of the SHA-1 thumbprint Windows shows: enough
// to find the certificate, and short of the 40 hex digits of a key fingerprint.
func thumbprint(der []byte) string {
	sum := sha1.Sum(der) //nolint:gosec // G401: the Windows thumbprint, not a signature.
	return strings.ToUpper(hex.EncodeToString(sum[:4]))
}

func certKey(c *x509.Certificate) (algo string, bits int) {
	switch k := c.PublicKey.(type) {
	case *rsa.PublicKey:
		return "RSA", k.N.BitLen()
	case *ecdsa.PublicKey:
		return "ECDSA", k.Curve.Params().BitSize
	case ed25519.PublicKey:
		return "Ed25519", 0
	}
	return c.PublicKeyAlgorithm.String(), 0
}

// certKind: a key that encrypts or agrees on keys protects data that can be
// recorded now; one that only signs can wait.
func certKind(c *x509.Certificate) Kind {
	switch {
	case c.KeyUsage&(x509.KeyUsageKeyEncipherment|x509.KeyUsageDataEncipherment) != 0:
		return Encryption
	case c.KeyUsage&x509.KeyUsageKeyAgreement != 0:
		return KeyExchange
	}
	return Signature
}

func expiry(c *x509.Certificate, now time.Time) string {
	day := c.NotAfter.UTC().Format(time.DateOnly)
	if now.After(c.NotAfter) {
		return "expired " + day
	}
	return "expires " + day
}
