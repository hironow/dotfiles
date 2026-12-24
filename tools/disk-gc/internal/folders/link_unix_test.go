//go:build !windows

package folders

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
}

// Only Unix has links that lead from one folder of the tree to another, and
// those do not leave the tree.
func TestALinkWithinTheTreeIsNotListed(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "tools/go/1.25.0/x", "logs/old.log")
	link(t, "tools", filepath.Join(parent, "_tool"))
	link(t, "logs", filepath.Join(parent, "_diag"))
	opened := treeAt(t, parent)
	if entries, err := opened.List("_tool"); !errors.Is(err, ErrLink) || len(entries) != 0 {
		t.Errorf("listed %v, error %v", entries, err)
	}
	if files, err := opened.Files("_diag"); !errors.Is(err, ErrLink) || len(files) != 0 {
		t.Errorf("found %v, error %v", files, err)
	}
}
