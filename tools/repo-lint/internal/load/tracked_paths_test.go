package load

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/repo-lint/internal/rules"
)

func TestFilesTrackedPathsListsIndexEntriesWithoutReadingFiles(t *testing.T) {
	root := t.TempDir()
	git := func(input string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Stdin = strings.NewReader(input)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git("", "init", "-q", "--object-format=sha1")
	write(t, root, "nested/with space.js", "// staged\n")
	write(t, root, "conflicted.ts", "// conflict\n")
	write(t, root, "untracked.js", "// untracked\n")
	git("", "add", "--", "nested/with space.js", "conflicted.ts")
	if err := os.Remove(filepath.Join(root, "nested", "with space.js")); err != nil {
		t.Fatal(err)
	}
	blob := git("", "rev-parse", ":conflicted.ts")
	conflict := fmt.Sprintf("0 %s\tconflicted.ts\n100644 %s 1\tconflicted.ts\n100644 %s 2\tconflicted.ts\n100644 %s 3\tconflicted.ts\n", strings.Repeat("0", len(blob)), blob, blob, blob)
	git(conflict, "update-index", "--index-info")
	git("", "update-index", "--add", "--cacheinfo", "160000,0123456789abcdef0123456789abcdef01234567,linked.js")

	files := Files{Root: root}
	want := []string{"conflicted.ts", "conflicted.ts", "conflicted.ts", "linked.js", "nested/with space.js"}
	got, err := files.Load(rules.Input{Path: "**/*", Format: rules.TrackedPaths, Glob: true})
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("paths = %#v, %v; want %#v", got, err, want)
	}
}
