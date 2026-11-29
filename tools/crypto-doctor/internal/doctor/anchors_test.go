package doctor

import (
	"strings"
	"testing"
	"time"
)

func TestEveryAnchorIsComplete(t *testing.T) {
	b := Embedded()
	if len(b.Anchors) < 5 {
		t.Fatalf("baseline has %d anchors", len(b.Anchors))
	}
	for _, a := range b.Anchors {
		if len(a.Fingerprint) != 40 || a.Algorithm == "" || a.Bits == 0 || a.Protects == "" || !strings.HasPrefix(a.Source, "https://") {
			t.Errorf("anchor lacks a fingerprint, a type, what it protects or a source: %+v", a)
		}
	}
	if _, err := parseBaseline([]byte(strings.Replace(string(baselineJSON), `"fingerprint": "24853EC9F655CE80B48E6C3A8B81C9D17413A06D"`, `"fingerprint": "24853EC9"`, 1))); err == nil {
		t.Error("an anchor with a short fingerprint was accepted")
	}
}

func TestAnchorFindings(t *testing.T) {
	b := Embedded()
	fs := AnchorFindings(b, b.Checked)
	if len(fs) != len(b.Anchors) {
		t.Fatalf("%d findings for %d anchors", len(fs), len(b.Anchors))
	}
	mise := find(fs, "crypto-anchor", "24853EC9F655CE80B48E6C3A8B81C9D17413A06D")
	if mise == nil || mise.Level != "INFO" {
		t.Fatalf("the mise key is not INFO: %+v", fs)
	}
	for _, want := range []string{"RSA 4096", "if RSA alone is broken: broken", "against a quantum computer: broken", "vendor", ".cursor/install.sh", "2028-01-02"} {
		if !strings.Contains(mise.Detail, want) {
			t.Errorf("the mise line lacks %q: %s", want, mise.Detail)
		}
	}
	flow := find(fs, "crypto-anchor", "968479A1AFF927E37D1A566BB5690EEEBB952194")
	if flow == nil || !strings.Contains(flow.Detail, "not pinned in this repository") {
		t.Errorf("the GitHub web-flow key does not say it is not pinned here: %+v", flow)
	}
}

func TestAnExpiredAnchorSaysSo(t *testing.T) {
	b := Embedded()
	fs := AnchorFindings(b, time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC))
	f := find(fs, "crypto-anchor", "24853EC9F655CE80B48E6C3A8B81C9D17413A06D")
	if f == nil || f.Level != "INFO" || !strings.Contains(f.Detail, "expired on 2028-01-02") {
		t.Errorf("a key past its expiry does not say so: %+v", f)
	}
}

func TestRunListsTheAnchors(t *testing.T) {
	m := machine(t)
	b := Embedded()
	fs := Run(t.Context(), m, nil, b.Checked)
	if find(fs, "crypto-anchor", "35BAA0B33E9EB396F59CA838C0BA5CE6DC6315A3") == nil {
		t.Errorf("Run does not list the trust anchors: %+v", fs)
	}
}
