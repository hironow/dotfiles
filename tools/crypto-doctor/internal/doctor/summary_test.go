package doctor

import (
	"slices"
	"testing"
)

func TestSummarize(t *testing.T) {
	full := []Finding{
		{"INFO", "crypto-premise", "ECC alone does not survive a quantum computer"},
		{"OK", "crypto-baseline", "checked"},
		{"WARN", "crypto-ssh-key", "~/.ssh/a.pub (RSA 3072)"},
		{"INFO", "crypto-ssh-key", "~/.ssh/b.pub (Ed25519)"},
		{"INFO", "crypto-ssh-key", "~/.ssh/c.pub (Ed25519)"},
		{"INFO", "crypto-ssh-host", "~/.ssh/known_hosts: 4 RSA"},
		{"INFO", "crypto-anchor", "Google Cloud apt"},
		{"INFO", "crypto-anchor", "mise release"},
		{"ERR", "crypto-home", "x"},
		{"INFO", "crypto-coverage", "not scanned yet"},
	}
	got := Summarize(full)
	if got[0] != full[0] {
		t.Errorf("the first line is not the premise: %+v", got[0])
	}
	pick := func(fs []Finding, keep func(Finding) bool) []Finding {
		return slices.DeleteFunc(slices.Clone(fs), func(f Finding) bool { return !keep(f) })
	}
	notInfo := func(f Finding) bool { return f.Level != "INFO" }
	if !slices.Equal(pick(got, notInfo), pick(full, notInfo)) {
		t.Errorf("OK, WARN and ERR lines changed:\n%+v\n%+v", pick(got, notInfo), pick(full, notInfo))
	}
	for _, keep := range []Finding{full[5], full[9]} {
		if !slices.Contains(got, keep) {
			t.Errorf("a name with one INFO line lost its text: %+v", keep)
		}
	}
	count := map[string]int{}
	for _, f := range got {
		if f.Level == "INFO" {
			count[f.Name]++
		}
	}
	for name, n := range count {
		if n != 1 {
			t.Errorf("%s has %d INFO lines in the summary", name, n)
		}
	}
	merged := got[slices.IndexFunc(got, func(f Finding) bool { return f.Name == "crypto-anchor" })]
	if merged.Detail != "2 items; `just crypto-doctor` lists each one." {
		t.Errorf("merged line = %q", merged.Detail)
	}
}
