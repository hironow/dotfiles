package load

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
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

	// Stage only the modes: Windows does not have to create any links.
	link := "nested/link with space"
	if runtime.GOOS != "windows" {
		link += "\nnewline" // Git for Windows may reject control characters during index validation.
	}
	git("", "update-index", "--add", "--cacheinfo", "120000,"+blob+","+link)
	git("", "update-index", "--add", "--cacheinfo", "100755,"+blob+",executable")
	git(fmt.Sprintf("120000 %s 2\tconflicted.ts\n", blob), "update-index", "--index-info")
	want = []string{"conflicted.ts", link}
	got, err = files.Load(rules.Input{Path: "**/**", Format: rules.TrackedSymlinks, Glob: true})
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("symlinks = %#v, %v; want %#v", got, err, want)
	}
}

func TestFilesTrackedInventoryRequiresGitGlob(t *testing.T) {
	files := Files{Root: t.TempDir()}
	for _, format := range []rules.Format{rules.TrackedPaths, rules.TrackedSymlinks} {
		for _, input := range []rules.Input{
			{Format: format, Path: "notes.txt"},
			{Format: format, Path: "*.txt", Glob: true, FilesystemGlob: true},
		} {
			if _, err := files.Load(input); err == nil {
				t.Errorf("Load(%+v) accepted a tracked inventory without a Git glob", input)
			}
		}
	}
}
