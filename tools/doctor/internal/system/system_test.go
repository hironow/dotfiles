package system_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

var _ port.Files = system.Files{}

func TestAPathIsFollowedThroughEveryLinkOnTheWay(t *testing.T) {
	t.Parallel()
	// The folder of a test can be behind a link itself, as on macOS.
	root, err := filepath.EvalSymlinks(tree(t, map[string]string{"2.0/usr/bin/git": ""}))
	if err != nil {
		t.Fatal(err)
	}
	folderLink(t, filepath.Join(root, "2.0"), filepath.Join(root, "current"))
	folderLink(t, filepath.Join(root, "current"), filepath.Join(root, "again"))
	for from, want := range map[string]string{
		"2.0/usr/bin": "2.0/usr/bin", "current": "2.0", "current/usr/bin/git": "2.0/usr/bin/git", "again/usr/bin": "2.0/usr/bin",
	} {
		got, err := system.Files{}.Target(filepath.Join(root, from))
		if err != nil || got != filepath.Join(root, want) {
			t.Errorf("Target(%q) = %q, %v; want %q", from, got, err, want)
		}
	}
	if got, err := (system.Files{}).Target(filepath.Join(root, "current", "gone")); err == nil {
		t.Errorf("Target of a path that is not there = %q, want an error", got)
	}
}

// folderLink leads from a name to a folder, on Windows with a junction as
// scoop makes one: a symbolic link needs more rights there.
func folderLink(t *testing.T, folder, name string) {
	t.Helper()
	if runtime.GOOS != "windows" {
		must(t, os.Symlink(folder, name))
		return
	}
	if out, err := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", name, folder).CombinedOutput(); err != nil {
		t.Fatalf("mklink: %v: %s", err, out)
	}
}

func TestAPatternFindsFilesBelowAFolderWhateverItsName(t *testing.T) {
	t.Parallel()
	// The name of the folder is no pattern, even when it looks like one.
	root := filepath.Join(tree(t, map[string]string{
		"[mk]/x/1/f.json": "", "[mk]/w/1/f.json": "", "[mk]/x/f.json": "", "other/x/1/f.json": "",
	}), "[mk]")
	got, err := system.Files{}.Glob(root, "*/*/f.json")
	if want := []string{"w/1/f.json", "x/1/f.json"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("Glob() = %q, %v; want %q", got, err, want)
	}
	for _, gone := range []string{"", filepath.Join(root, "gone")} {
		if got, err := (system.Files{}).Glob(gone, "*"); err != nil || got != nil {
			t.Errorf("Glob(%q) = %q, %v; want none", gone, got, err)
		}
	}
}
