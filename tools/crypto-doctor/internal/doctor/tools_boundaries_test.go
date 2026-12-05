package doctor

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

func TestCompareVersionPadsShorterBaseline(t *testing.T) {
	if got := compareVersion("1.24.0", "1.24"); got != 0 {
		t.Errorf("trailing zero patch: got %d, want equal", got)
	}
}

func TestOpenSSLUsesReportedAlgorithms(t *testing.T) {
	for _, tc := range []struct{ name, version, algorithms, level string }{
		{"list available without version banner", "", "ML-KEM-768", "OK"},
		{"successful list without expected algorithm", "OpenSSL fixture", "RSA", "INFO"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := toolsMachine(map[host.Cmd]string{host.OpenSSLVersion: tc.version, host.OpenSSLListKEM: tc.algorithms})
			if f := openssl(t.Context(), in, Baseline{}); f.Level != tc.level {
				t.Errorf("level = %s, want %s: %s", f.Level, tc.level, f.Detail)
			}
		})
	}
}

func TestToolFeatureStartsAtBaselineVersion(t *testing.T) {
	b := Baseline{Tools: []BaselineTool{{Tool: "go", Since: "1.24"}, {Tool: "gnupg", Since: "2.5.1"}}}
	for _, f := range []Finding{
		goTool(goMachine("go1.24", nil), b),
		gnupg(t.Context(), toolsMachine(map[host.Cmd]string{host.GPGVersion: "gpg (GnuPG) 2.5.1"}), b),
	} {
		if f.Level != "OK" {
			t.Errorf("%s at its feature version = %s, want OK", f.Name, f.Level)
		}
	}
}

func TestUnrecognizedToolVersionIsNotAssessed(t *testing.T) {
	const banner = "version not available"
	for _, f := range []Finding{
		goTool(goMachine(banner, nil), Embedded()),
		gnupg(t.Context(), toolsMachine(map[host.Cmd]string{host.GPGVersion: banner}), Embedded()),
	} {
		if f.Level != "INFO" || !strings.Contains(f.Detail, "not assessed") {
			t.Errorf("unexpected assessment: %+v", f)
		}
	}
}
