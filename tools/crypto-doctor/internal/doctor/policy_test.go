package doctor

import (
	"strings"
	"testing"
	"time"
)

func TestTheBaselineRecordsChromesP256CADistrustAndCNSA(t *testing.T) {
	b := Embedded()
	chrome, ok := b.Policy("chrome-p256-ca-distrust")
	if !ok {
		t.Fatal("the baseline has no chrome-p256-ca-distrust policy")
	}
	if got := chrome.Effective.Format(time.DateOnly); got != "2027-03-15" {
		t.Errorf("Chrome's distrust takes effect on %s, want 2027-03-15", got)
	}
	if !strings.HasPrefix(chrome.Source, "https://blog.google/") || chrome.Checked.IsZero() {
		t.Errorf("the Chrome policy lacks its source or the date it was checked: %+v", chrome)
	}
	cnsa, ok := b.Policy("cnsa-1.0")
	if !ok || !strings.Contains(cnsa.Statement, "P-384") || !strings.HasPrefix(cnsa.Source, "https://") {
		t.Errorf("the baseline has no complete cnsa-1.0 policy: %+v", cnsa)
	}
}

func TestAnIncompletePolicyIsRefused(t *testing.T) {
	edits := map[string][2]string{
		"a renamed policy":         {`"name": "chrome-p256-ca-distrust"`, `"name": "chrome-p256"`},
		"an effective date":        {`"effective": "2027-03-15"`, `"effective": "2027-15-03"`},
		"a checked date":           {`"checked": "2026-12-04"`, `"checked": "soon"`},
		"a policy with no source":  {`"source": "https://blog.google/security/keeping-https-connections-safe-in-chrome/"`, `"source": ""`},
		"a policy with no content": {`"statement": "CNSA 1.0 uses ECDSA and ECDH on the curve P-384, and RSA of 3072 bits or more (CNSSP-15 Annex B; RFC 9151 is its TLS profile)"`, `"statement": ""`},
	}
	for name, e := range edits {
		t.Run(name, func(t *testing.T) {
			if !strings.Contains(string(baselineJSON), e[0]) {
				t.Fatalf("the baseline has no %s to edit", e[0])
			}
			edited := strings.Replace(string(baselineJSON), e[0], e[1], 1)
			if _, err := parseBaseline([]byte(edited)); err == nil {
				t.Errorf("%s was accepted", name)
			}
		})
	}
}
