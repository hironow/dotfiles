package doctor

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1" //nolint:gosec // G505: the Windows thumbprint is SHA-1 by definition; nothing is signed with it.
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"errors"
	"math/big"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
)

var certNow = time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)

const nameCanary = "CANARY-PERSON-NAME"

// selfSigned makes a certificate whose names hold a canary that must never be
// printed.
func selfSigned(t *testing.T, key crypto.Signer, usage x509.KeyUsage, notAfter time.Time) []byte {
	t.Helper()
	tmpl := &x509.Certificate{
		SerialNumber:   big.NewInt(1),
		Subject:        pkix.Name{CommonName: nameCanary, Organization: []string{nameCanary}},
		EmailAddresses: []string{"canary-person@example.com"},
		NotBefore:      certNow.AddDate(-1, 0, 0),
		NotAfter:       notAfter,
		KeyUsage:       usage,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func thumbprintPrefix(der []byte) string {
	sum := sha1.Sum(der) //nolint:gosec // G401: the Windows thumbprint, not a signature.
	return strings.ToUpper(hex.EncodeToString(sum[:4]))
}

func certMachine(ders [][]byte, err error) *fake.Inspector {
	return &fake.Inspector{OS: "windows", HomeDir: "C:/Users/u", Certs: ders, CertsErr: err}
}

func TestPersonalCertificatesAreInfoAndNeverNamed(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	rsaCert := selfSigned(t, rsaKey, x509.KeyUsageDigitalSignature, certNow.AddDate(1, 0, 0))
	ecCert := selfSigned(t, ecKey, x509.KeyUsageDigitalSignature, certNow.AddDate(1, 0, 0))
	fs, read := CollectCerts(certMachine([][]byte{rsaCert, ecCert}, nil), certNow)
	if !read {
		t.Error("a store that was read is not reported as read")
	}
	f := find(fs, "crypto-cert", "(RSA 2048, signature)")
	if f == nil || f.Level != "INFO" {
		t.Fatalf("an RSA certificate is not INFO with its size: %+v", fs)
	}
	for _, want := range []string{thumbprintPrefix(rsaCert), "ECDSA P-384", "expires 2027-11-30", `CurrentUser\My`} {
		if !strings.Contains(f.Detail, want) {
			t.Errorf("the RSA certificate line lacks %q: %s", want, f.Detail)
		}
	}
	if f := find(fs, "crypto-cert", "(ECDSA 256, signature)"); f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, thumbprintPrefix(ecCert)) {
		t.Errorf("an ECDSA certificate is not INFO with its curve and thumbprint: %+v", fs)
	}
	for _, f := range fs {
		if strings.Contains(f.Detail, "CANARY") || strings.Contains(f.Detail, "canary-person") {
			t.Errorf("a certificate's name is printed: %s", f.Detail)
		}
	}
}

func TestAnEncryptionCertificateIsExposedToHarvestNow(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der := selfSigned(t, key, x509.KeyUsageKeyEncipherment, certNow.AddDate(1, 0, 0))
	fs, _ := CollectCerts(certMachine([][]byte{der}, nil), certNow)
	if f := find(fs, "crypto-cert", "(RSA 2048, encryption)"); f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "harvest now") {
		t.Errorf("an encryption certificate does not say harvest now, decrypt later: %+v", fs)
	}
}

func TestAnExpiredCertificateSaysSo(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der := selfSigned(t, key, x509.KeyUsageDigitalSignature, certNow.AddDate(0, 0, -1))
	fs, _ := CollectCerts(certMachine([][]byte{der}, nil), certNow)
	if f := find(fs, "crypto-cert", "expired 2026-11-29"); f == nil {
		t.Errorf("an expired certificate does not say so: %+v", fs)
	}
}

func TestACertificateStoreThatCannotBeReadIsNotAssessed(t *testing.T) {
	fs, read := CollectCerts(certMachine(nil, errors.New("Access is denied.")), certNow)
	if read || len(fs) != 1 || fs[0].Level != "INFO" || !strings.Contains(fs[0].Detail, "not assessed") || !strings.Contains(fs[0].Detail, "Access is denied.") {
		t.Errorf("a store that cannot be read is not one INFO not assessed line: read=%v %+v", read, fs)
	}
}

func TestAnEmptyOrAbsentCertificateStoreHoldsNoCertificate(t *testing.T) {
	for _, m := range []*fake.Inspector{certMachine(nil, nil), certMachine(nil, errNotFoundForTest)} {
		fs, read := CollectCerts(m, certNow)
		if !read || len(fs) != 1 || fs[0].Level != "INFO" || !strings.Contains(fs[0].Detail, "no certificate") {
			t.Errorf("an empty or absent store is not read with one INFO line: read=%v %+v", read, fs)
		}
	}
}

func TestACertificateThatDoesNotParseIsNotAssessed(t *testing.T) {
	fs, _ := CollectCerts(certMachine([][]byte{[]byte("junk")}, nil), certNow)
	if f := find(fs, "crypto-cert", "does not parse"); f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "not assessed") {
		t.Errorf("a certificate that does not parse is not INFO not assessed: %+v", fs)
	}
}

func TestTheCertificateStoreIsReadOnlyOnWindows(t *testing.T) {
	m := certMachine([][]byte{[]byte("junk")}, nil)
	m.OS = "linux"
	if fs, read := CollectCerts(m, certNow); len(fs) != 0 || read || m.CertsAsked {
		t.Errorf("the Windows certificate store was read on linux: read=%v asked=%v %+v", read, m.CertsAsked, fs)
	}
}
