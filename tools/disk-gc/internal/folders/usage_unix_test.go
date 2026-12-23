//go:build !windows

package folders

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// du is the judge: it counts the blocks of the disk, and a file with two names
// once. The cache of uv has two names for most of its files.
func TestMeasureCountsWhatDuCounts(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "cache/small", "cache/sub/other", "cache/empty/", "elsewhere")
	if err := os.WriteFile(filepath.Join(parent, "cache", "large"), make([]byte, 1<<20), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(filepath.Join(parent, "cache", "large"), filepath.Join(parent, "cache", "sub", "again")); err != nil {
		t.Fatal(err)
	}
	link(t, filepath.Join(parent, "elsewhere"), filepath.Join(parent, "cache", "linked"))

	out, err := exec.CommandContext(t.Context(), "du", "-sk", filepath.Join(parent, "cache")).Output()
	if err != nil {
		t.Fatal(err)
	}
	want, err := strconv.ParseInt(strings.Fields(string(out))[0], 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	if got := Measure(filepath.Join(parent, "cache")).Bytes; (got+1023)/1024 != want {
		t.Errorf("%d bytes, du says %d KiB", got, want)
	}
}
