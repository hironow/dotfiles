package doctor

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/crypto-doctor/fake"
	"github.com/hironow/dotfiles/tools/crypto-doctor/internal/host"
)

func toolsMachine(cmds map[host.Cmd]string) *fake.Inspector {
	return &fake.Inspector{OS: "darwin", HomeDir: "/home/u", Cmds: cmds}
}

func TestCompareVersion(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"1.27.4", "1.24", 1},
		{"1.24", "1.24.0", 0},
		{"1.23.9", "1.24", -1},
		{"2.5.24", "2.5.1", 1},
		{"2.4.7", "2.5.1", -1},
		{"3.5.0", "3.5.0", 0},
		{"4.1.0", "3.5.0", 1},
	}
	for _, c := range cases {
		if got := compareVersion(c.a, c.b); got != c.want {
			t.Errorf("compareVersion(%s, %s) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestToolsOpenSSL(t *testing.T) {
	kem := "  { 2.16.840.1.101.3.4.4.2, id-alg-ml-kem-768, ML-KEM-768, MLKEM768 } @ default\n"
	fs := CollectTools(context.Background(), toolsMachine(map[host.Cmd]string{host.OpenSSLListKEM: kem, host.OpenSSLVersion: "OpenSSL 4.1.0 23 Oct 2026 (Library: OpenSSL 4.1.0 23 Oct 2026)\n"}), Embedded())
	if f := find(fs, "crypto-tool-openssl", "ML-KEM"); f == nil || f.Level != "OK" {
		t.Errorf("an openssl that lists ML-KEM is not OK: %+v", fs)
	}
	fs = CollectTools(context.Background(), toolsMachine(map[host.Cmd]string{host.OpenSSLVersion: "LibreSSL 3.3.6\n"}), Embedded())
	f := find(fs, "crypto-tool-openssl", "LibreSSL 3.3.6")
	if f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "3.5.0") || !strings.Contains(f.Detail, "https://") {
		t.Errorf("an openssl without ML-KEM is not INFO with the version that added it and its source: %+v", fs)
	}
	if f := find(CollectTools(context.Background(), toolsMachine(nil), Embedded()), "crypto-tool-openssl", "not on PATH"); f == nil || f.Level != "INFO" {
		t.Errorf("a machine without openssl is not INFO")
	}
}

func goMachine(version string, err error) *fake.Inspector {
	return &fake.Inspector{OS: "darwin", HomeDir: "/home/u", Go: version, GoErr: err}
}

func TestToolsGo(t *testing.T) {
	fs := CollectTools(context.Background(), goMachine("go1.27.4", nil), Embedded())
	if f := find(fs, "crypto-tool-go", "go1.27.4"); f == nil || f.Level != "OK" || !strings.Contains(f.Detail, "X25519MLKEM768") {
		t.Errorf("Go 1.27 is not OK with the default hybrid: %+v", fs)
	}
	fs = CollectTools(context.Background(), goMachine("go1.22.1", nil), Embedded())
	if f := find(fs, "crypto-tool-go", "go1.22.1"); f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "1.24") {
		t.Errorf("Go 1.22 is not INFO naming 1.24: %+v", fs)
	}
	if f := find(CollectTools(context.Background(), goMachine("", nil), Embedded()), "crypto-tool-go", "not on PATH"); f == nil || f.Level != "INFO" {
		t.Errorf("a machine without go is not INFO")
	}
}

// A shim (mise) or a wrapper (aqua-proxy) is not run: running go writes Go's
// telemetry counters. The version stays unassessed, never OK.
func TestToolsGoBehindAShimIsNotAssessed(t *testing.T) {
	fs := CollectTools(context.Background(), goMachine("", host.ErrNotGoCommand), Embedded())
	f := find(fs, "crypto-tool-go", "shim")
	if f == nil || f.Level != "INFO" {
		t.Fatalf("a go behind a shim is not INFO: %+v", fs)
	}
	for _, want := range []string{"telemetry", "`go version`", "1.24"} {
		if !strings.Contains(f.Detail, want) {
			t.Errorf("the shim line lacks %q: %s", want, f.Detail)
		}
	}
}

func TestToolsGnuPG(t *testing.T) {
	fs := CollectTools(context.Background(), toolsMachine(map[host.Cmd]string{host.GPGVersion: "gpg (GnuPG) 2.5.24\nlibgcrypt 1.12.4\n"}), Embedded())
	f := find(fs, "crypto-tool-gnupg", "2.5.24")
	if f == nil || f.Level != "OK" || !strings.Contains(f.Detail, "addkey") || !strings.Contains(f.Detail, "development") {
		t.Errorf("GnuPG 2.5.24 is not OK with how to add a Kyber subkey and the branch caveat: %+v", fs)
	}
	if !strings.Contains(f.Detail, "no post-quantum signature") {
		t.Errorf("the GnuPG line does not say signatures have no post-quantum form: %s", f.Detail)
	}
	fs = CollectTools(context.Background(), toolsMachine(map[host.Cmd]string{host.GPGVersion: "gpg (GnuPG) 2.4.7\n"}), Embedded())
	if f := find(fs, "crypto-tool-gnupg", "2.4.7"); f == nil || f.Level != "INFO" {
		t.Errorf("GnuPG 2.4 is not INFO: %+v", fs)
	}
}

func TestBaselineReview(t *testing.T) {
	b := Embedded()
	if f := b.ReviewFinding(b.Checked.AddDate(0, 0, 1)); f.Level != "OK" || !strings.Contains(f.Detail, b.Checked.Format(time.DateOnly)) {
		t.Errorf("a fresh baseline is not OK with its date: %+v", f)
	}
	if f := b.ReviewFinding(b.ReviewBy.AddDate(0, 0, 1)); f.Level != "WARN" || !strings.Contains(f.Detail, "review") {
		t.Errorf("an overdue baseline is not WARN: %+v", f)
	}
	if len(b.Tools) < 4 {
		t.Fatalf("baseline has %d tools", len(b.Tools))
	}
	for _, tool := range b.Tools {
		if !strings.HasPrefix(tool.Source, "https://") || tool.Since == "" || tool.Feature == "" {
			t.Errorf("baseline entry lacks a source, a version or a feature: %+v", tool)
		}
	}
	if !b.ReviewBy.After(b.Checked) {
		t.Errorf("reviewBy %s is not after checked %s", b.ReviewBy, b.Checked)
	}
}

func TestTheBaselineHasEveryToolTheDoctorAsksAbout(t *testing.T) {
	b := Embedded()
	for _, name := range baselineTools {
		if _, ok := b.Tool(name); !ok {
			t.Errorf("baseline.json has no %q row: the doctor would judge %s against nothing", name, name)
		}
	}
	if _, err := parseBaseline([]byte(`{"checked":"2026-11-30","reviewBy":"2027-02-28","tools":[{"tool":"go","feature":"f","since":"1.24","source":"https://x"}]}`)); err == nil {
		t.Error("a baseline without the openssh, openssl and gnupg rows was accepted")
	}
}
