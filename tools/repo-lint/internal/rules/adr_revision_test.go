package rules

import (
	"strings"
	"testing"
)

func TestADRRevision(t *testing.T) {
	for _, status := range []string{"**Status:** Accepted", "- **status**: Accepted; partly superseded", "- **Status:** Superseded by 0002"} {
		old := "# Record\n\n" + status + "\n\n## Decision\nKeep A.\n"
		revised := strings.Replace(old, status, "**Status:** Superseded by [0104](0104-new.md)", 1)
		for _, tc := range []struct {
			name, next string
			ok         bool
		}{
			{"no change", old, true}, {"status only", revised, true}, {"hidden edit", strings.Replace(revised, "Keep A.", "Keep B.", 1), false}, {"deletion or rename", "", false}, {"downgrade", strings.Replace(old, status, "**Status:** Proposed", 1), false},
		} {
			if got := ADRRevision(old, tc.next); got != tc.ok {
				t.Errorf("%s (%s): %v, want %v", tc.name, status, got, tc.ok)
			}
		}
	}
	if !ADRRevision("**Status:** Proposed\nDraft.\n", "**Status:** Accepted\nFinal.\n") {
		t.Fatal("proposals must remain editable until acceptance")
	}
}
