//go:build !windows

package folders

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
)

// somebody is a user who is not root.
const somebody = 1000

// twoUsers skips a test that needs folders of two users: only root can make
// them.
func twoUsers(t *testing.T) {
	t.Helper()
	if os.Geteuid() != 0 {
		t.Skip("only root can make folders of two users")
	}
}

func give(t *testing.T, path string) {
	t.Helper()
	if err := os.Lchown(path, somebody, somebody); err != nil {
		t.Fatal(err)
	}
}

// The hourly sweep runs as root, and the one at the end of a job as the user of
// the runner, who has to clear what the first one leaves.
func TestTheTrashOfRootBelongsToTheOwnerOfTheTree(t *testing.T) {
	twoUsers(t)
	parent := t.TempDir()
	fill(t, parent, "cache/x")
	give(t, parent)
	retire(t, parent, "cache")
	for _, path := range []string{cleanup.Trash, cleanup.Trash + "/0"} {
		info, err := os.Lstat(filepath.Join(parent, path))
		if err != nil {
			t.Fatal(err)
		}
		if got := ownerOf(info).user; got != somebody {
			t.Errorf("%s belongs to %d", path, got)
		}
	}
}

// The owner of the tree can swap what root just made for something else, before
// root gives it away.
func TestOnlyANewFolderIsGivenAway(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "new/", "file", "full/x")
	for name, target := range map[string]string{"to-file": "file", "to-full": "full"} {
		link(t, target, filepath.Join(parent, name))
	}
	opened := treeAt(t, parent)
	for name, want := range map[string]bool{"new": true, "file": false, "full": false, "to-file": false, "to-full": false, "gone": false} {
		dir, err := opened.openNew(name)
		if err == nil {
			_ = dir.Close()
		}
		if got := err == nil; got != want {
			t.Errorf("%s: given away %v, error %v", name, got, err)
		}
	}
}

// The owner of the tree can leave a link with the name of the new folder, to
// pick a file of root for the hand-over.
func TestAFileOfRootUnderTheNameOfANewFolderIsNotGivenAway(t *testing.T) {
	twoUsers(t)
	parent := t.TempDir()
	fill(t, parent, "precious")
	give(t, parent)
	planted := filepath.Join(parent, cleanup.Trash)
	link(t, "precious", planted)
	give(t, planted)
	if err := treeAt(t, parent).handOver(cleanup.Trash); err == nil {
		t.Error("gave away what the link leads to")
	}
	info, err := os.Lstat(filepath.Join(parent, "precious"))
	if err != nil {
		t.Fatal(err)
	}
	if got := ownerOf(info).user; got != 0 {
		t.Errorf("the file of root belongs to %d", got)
	}
}

func TestALinkToAFolderOfAnotherUserIsNotFollowed(t *testing.T) {
	twoUsers(t)
	parent, ofRoot := t.TempDir(), t.TempDir()
	fill(t, ofRoot, "precious")
	give(t, parent)
	planted := filepath.Join(parent, "install")
	link(t, ofRoot, planted)
	give(t, planted)
	if _, err := Open(planted); err == nil || !strings.Contains(err.Error(), "another user") {
		t.Errorf("opened a folder of root: %v", err)
	}
	if _, err := treeAt(t, parent).Sub("install"); err == nil || !strings.Contains(err.Error(), "another user") {
		t.Errorf("opened a folder of root below the tree: %v", err)
	}
	if got := treeAt(t, parent).Owner(); got != somebody {
		t.Errorf("the tree belongs to %d", got)
	}
}
