package fileguard

import "testing"

func TestPolicyFileExemptionRequiresAnExactBaseName(t *testing.T) {
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if !exempt(name, true) || !exempt("/repo/"+name, true) || exempt("not-"+name, true) {
			t.Errorf("unexpected policy file exemption for %s", name)
		}
	}
}
