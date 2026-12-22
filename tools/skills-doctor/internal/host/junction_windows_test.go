package host_test

import (
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/skills-doctor/internal/host"
)

// The skills CLI installs with junctions on Windows, and Go does not call a
// junction a symbolic link.
func TestDiskFollowsAJunction(t *testing.T) {
	root := writeTree(t, map[string]string{"/agent/skills/.k": "", "/store/bad/SKILL.md": "x"})
	for name, target := range map[string]string{
		filepath.Join(root, "agent", "skills", "bad"): filepath.Join(root, "store", "bad"),
		filepath.Join(root, "store", "bad", "up"):     filepath.Join(root, "store", "bad"),
	} {
		if out, err := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", name, target).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v\n%s", err, out)
		}
	}
	through := filepath.Join(root, "agent", "skills", "bad", "SKILL.md")
	if real, err := host.Real(through); err != nil || real != filepath.Join(root, "store", "bad", "SKILL.md") {
		t.Errorf("Real(%s) = %s, %v", through, real, err)
	}
	got, unread := collect(t, host.Disk{Roots: []string{filepath.Join(root, "agent")}, Home: root}, filepath.ToSlash(root))
	if want := []string{"/store/bad/SKILL.md"}; !slices.Equal(names(got), want) || len(unread) != 0 {
		t.Errorf("got %v, unread %v", names(got), unread)
	}
	if len(got) == 1 && !strings.HasPrefix(names(got)[0], "/store/") {
		t.Errorf("the file must be read under its real path: %v", names(got))
	}
}
