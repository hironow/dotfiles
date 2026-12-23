package folders

import (
	"os/exec"
	"testing"
)

// link makes a junction. Unlike a symbolic link, it needs no privilege, and it
// is what a person uses to put a cache on another drive.
func link(t *testing.T, target, path string) {
	t.Helper()
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", path, target).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}
