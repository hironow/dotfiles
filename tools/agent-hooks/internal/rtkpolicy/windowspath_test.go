package rtkpolicy

import "testing"

func TestSplitRootWindowsSeparatesDriveFromRoot(t *testing.T) {
	// These lexical drives have no root and no remaining components.
	for _, path := range []string{`C:`, `\\?\UNC\`} {
		drive, root, rest := splitRootWindows(path)
		if drive != path || root != "" || rest != "" {
			t.Errorf("splitRootWindows(%q) = %q, %q, %q; want drive only", path, drive, root, rest)
		}
	}
}
