package host

import (
	"path/filepath"
	"testing"
)

// Between two reads an installer can take a folder away. One that was seen in a
// skill is missed, and one that was only a place to look is not.
func TestAFolderThatWentAwayIsMissedOnlyInASkill(t *testing.T) {
	for _, insideSkill := range []bool{true, false} {
		w := &walk{ctx: t.Context(), seen: map[string]bool{}}
		w.dir(filepath.Join(t.TempDir(), "gone"), insideSkill)
		if (len(w.unread) == 1) != insideSkill {
			t.Errorf("inside a skill %v: unread %v", insideSkill, w.unread)
		}
	}
}
