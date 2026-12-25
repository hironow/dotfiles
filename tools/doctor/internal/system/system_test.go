package system_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

var _ port.Files = system.Files{}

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
