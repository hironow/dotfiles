package doctor

import "testing"

func TestFindingStringPreservesPrintableDetail(t *testing.T) {
	f := Finding{Level: "INFO", Name: "crypto-fixture", Detail: "Policy reviewed"}
	if got, want := f.String(), "INFO crypto-fixture - Policy reviewed"; got != want {
		t.Errorf("finding = %q, want %q", got, want)
	}
}
