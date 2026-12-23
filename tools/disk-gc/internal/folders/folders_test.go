package folders

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
)

// fill writes files below dir; a name that ends in "/" is an empty folder.
func fill(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		path := filepath.Join(dir, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(path, 0o755); err != nil {
				t.Fatal(err)
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// tree lists what is below dir, with "/".
func tree(t *testing.T, dir string) []string {
	t.Helper()
	var names []string
	err := filepath.WalkDir(dir, func(path string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if rel, _ := filepath.Rel(dir, path); rel != "." {
			names = append(names, filepath.ToSlash(rel))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func wantTree(t *testing.T, dir string, want ...string) {
	t.Helper()
	if got := tree(t, dir); !slices.Equal(got, want) {
		t.Errorf("in %s: %q, want %q", dir, got, want)
	}
}

func treeAt(t *testing.T, path string) *Tree {
	t.Helper()
	opened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(opened.Close)
	return opened
}

func retire(t *testing.T, parent string, names ...string) Retired {
	t.Helper()
	retired, err := treeAt(t, parent).Retire(names)
	if err != nil {
		t.Fatal(err)
	}
	return retired
}

func TestARetiredFolderLeavesItsPlaceWholeAndThenGoes(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "cache/a/b", "cache/c", "other/keep")
	retired := retire(t, parent, "cache")
	if _, err := os.Lstat(filepath.Join(parent, "cache")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder is still in its place: %v", err)
	}
	if got := strings.Join(tree(t, filepath.Join(parent, cleanup.Trash)), " "); !strings.HasSuffix(got, "/cache/a/b") && !strings.Contains(got, "/cache/a/b ") {
		t.Errorf("the trash does not hold the whole folder: %s", got)
	}
	if err := retired.Delete(); err != nil {
		t.Fatal(err)
	}
	wantTree(t, parent, "other", "other/keep")
}

func TestAFolderGoesBackAsItWas(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "00/x", "01/y", "README")
	before := tree(t, parent)
	retired := retire(t, parent, "00", "01")
	if left := retired.PutBack(); len(left) != 0 {
		t.Errorf("left in the trash: %q", left)
	}
	wantTree(t, parent, before...)
}

// A job that found nothing in the old place has made its own folder there.
func TestAFolderThatAJobMadeAgainIsNotOverwritten(t *testing.T) {
	for name, again := range map[string]string{"with a file": "cache/new", "still empty": "cache/"} {
		t.Run(name, func(t *testing.T) {
			parent := t.TempDir()
			fill(t, parent, "cache/old", "other/x")
			retired := retire(t, parent, "cache", "other")
			fill(t, parent, again)
			if left := retired.PutBack(); !slices.Equal(left, []string{"cache"}) {
				t.Errorf("left in the trash: %q", left)
			}
			if got, want := tree(t, filepath.Join(parent, "cache")), strings.TrimSuffix(strings.TrimPrefix(again, "cache/"), "/"); strings.Join(got, " ") != want {
				t.Errorf("the job's folder now holds %q", got)
			}
			if got := strings.Join(tree(t, filepath.Join(parent, cleanup.Trash)), " "); !strings.HasSuffix(got, "/cache/old") {
				t.Errorf("the old content is not whole in the trash: %s", got)
			}
			if _, err := os.Stat(filepath.Join(parent, "other", "x")); err != nil {
				t.Errorf("the other folder did not go back: %v", err)
			}
		})
	}
}

func TestTheNextSweepClearsWhatAnInterruptedOneLeft(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "cache/old")
	retire(t, parent, "cache") // and then the sweep was killed
	if !treeAt(t, parent).HasTrash() {
		t.Error("the leftover is not seen")
	}
	fill(t, parent, "cache/new")
	if err := treeAt(t, parent).ClearTrash(); err != nil {
		t.Fatal(err)
	}
	wantTree(t, parent, "cache", "cache/new")
	if treeAt(t, parent).HasTrash() {
		t.Error("the cleared trash is still seen")
	}
}

func TestAMissingFolderIsNotAnError(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "00/x")
	retired := retire(t, parent, "00", "7f")
	if got := retired.Moved(); !slices.Equal(got, []string{"00"}) {
		t.Errorf("moved %q", got)
	}
	if err := retired.Delete(); err != nil {
		t.Fatal(err)
	}
	wantTree(t, parent)
	if _, err := Open(filepath.Join(parent, "no", "such")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("opened a folder that does not exist: %v", err)
	}
}

// A cache may be a link to another disk. Neither the link nor what it points
// to is the sweep's to delete.
func TestALinkedFolderStaysWithItsTarget(t *testing.T) {
	parent, elsewhere := t.TempDir(), t.TempDir()
	fill(t, elsewhere, "data")
	link(t, elsewhere, filepath.Join(parent, "cache"))
	retired, err := treeAt(t, parent).Retire([]string{"cache"})
	if !errors.Is(err, ErrLink) || len(retired.Moved()) != 0 {
		t.Errorf("moved %q, error %v", retired.Moved(), err)
	}
	if _, err := os.Stat(filepath.Join(parent, "cache", "data")); err != nil {
		t.Error(err)
	}
	if got := Measure(filepath.Join(parent, "cache")); got.Bytes != 0 || got.Place != cleanup.Linked {
		t.Errorf("a link counts as %+v", got)
	}
}

func TestALinkInsideAFolderIsDeletedAndItsTargetIsNot(t *testing.T) {
	parent, elsewhere := t.TempDir(), t.TempDir()
	fill(t, elsewhere, "deep/data")
	large := bytes.Repeat([]byte("x"), 1<<20)
	if err := os.WriteFile(filepath.Join(elsewhere, "deep", "data"), large, 0o644); err != nil {
		t.Fatal(err)
	}
	fill(t, parent, "cache/file")
	link(t, elsewhere, filepath.Join(parent, "cache", "linked")) // the link itself may take a block
	if got := Measure(filepath.Join(parent, "cache")).Bytes; got >= int64(len(large)) {
		t.Errorf("the link's target was counted: %d bytes", got)
	}
	if err := retire(t, parent, "cache").Delete(); err != nil {
		t.Fatal(err)
	}
	wantTree(t, parent)
	wantTree(t, elsewhere, "deep", "deep/data")
}

// Whoever plants a link where the trash belongs must not choose where the
// sweep moves folders to, or what it deletes.
func TestATrashThatIsALinkIsRefused(t *testing.T) {
	parent, elsewhere := t.TempDir(), t.TempDir()
	fill(t, elsewhere, "precious")
	fill(t, parent, "cache/x")
	link(t, elsewhere, filepath.Join(parent, cleanup.Trash))
	if _, err := treeAt(t, parent).Retire([]string{"cache"}); !errors.Is(err, ErrLink) {
		t.Errorf("moved into a linked trash: %v", err)
	}
	if err := treeAt(t, parent).ClearTrash(); !errors.Is(err, ErrLink) {
		t.Errorf("cleared a linked trash: %v", err)
	}
	wantTree(t, elsewhere, "precious")
	if _, err := os.Stat(filepath.Join(parent, "cache", "x")); err != nil {
		t.Error(err)
	}
}

func TestAFileInTheWayOfTheTrashIsNotCalledALink(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "cache/x", cleanup.Trash)
	if retired, err := treeAt(t, parent).Retire([]string{"cache"}); err == nil || errors.Is(err, ErrLink) || len(retired.Moved()) != 0 {
		t.Errorf("moved %q, error %v", retired.Moved(), err)
	}
	if _, err := os.Stat(filepath.Join(parent, "cache", "x")); err != nil {
		t.Error(err)
	}
}

func TestRetiringNothingTouchesNothing(t *testing.T) {
	t.Chdir(t.TempDir())
	fill(t, ".", cleanup.Trash+"/")
	var nothing Retired
	if left := nothing.PutBack(); len(left) != 0 {
		t.Errorf("left %q", left)
	}
	if err := nothing.Delete(); err != nil {
		t.Error(err)
	}
	wantTree(t, ".", cleanup.Trash)
}

// Go makes the folders of its module cache read-only, so that they can be
// moved, but not emptied.
func TestAReadOnlyFolderIsDeleted(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "mod/example.com/m@v1/a.go", "mod/example.com/m@v1/sub/b.go")
	for _, path := range []string{"mod/example.com/m@v1/a.go", "mod/example.com/m@v1/sub/b.go"} {
		if err := os.Chmod(filepath.Join(parent, path), 0o444); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"mod/example.com/m@v1/sub", "mod/example.com/m@v1"} {
		if err := os.Chmod(filepath.Join(parent, path), 0o555); err != nil {
			t.Fatal(err)
		}
	}
	if err := retire(t, parent, "mod").Delete(); err != nil {
		t.Fatal(err)
	}
	wantTree(t, parent)
}

func TestAPathLongerThanWindowsOnceAllowedIsDeleted(t *testing.T) {
	parent := t.TempDir()
	deep := "cache/" + strings.Repeat(strings.Repeat("d", 60)+"/", 6) + "file"
	fill(t, parent, deep)
	if got := Measure(filepath.Join(parent, "cache")); got.Bytes < int64(len(deep)) || got.Newest.IsZero() {
		t.Errorf("the deep file was not measured: %+v", got)
	}
	if err := retire(t, parent, "cache").Delete(); err != nil {
		t.Fatal(err)
	}
	wantTree(t, parent)
}

// Windows refuses to move a folder while a program holds a file in it. The
// folder then stays whole, which a delete in place would not leave it.
func TestAFolderInUseStaysWholeOnWindows(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("only Windows refuses to move a folder with an open file")
	}
	parent := t.TempDir()
	fill(t, parent, "00/a", "01/b", "01/c")
	held, err := os.Open(filepath.Join(parent, "01", "c"))
	if err != nil {
		t.Fatal(err)
	}
	defer held.Close()
	retired, err := treeAt(t, parent).Retire([]string{"00", "01"})
	if err == nil || !slices.Equal(retired.Moved(), []string{"00"}) {
		t.Errorf("moved %q, error %v", retired.Moved(), err)
	}
	if err := retired.Delete(); err != nil {
		t.Fatal(err)
	}
	wantTree(t, parent, "01", "01/b", "01/c")
}

func TestOnlyOneSweepHoldsTheLock(t *testing.T) {
	path := filepath.Join(t.TempDir(), "not there yet", "lock")
	release, err := Lock(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(path); !errors.Is(err, ErrLocked) {
		t.Errorf("a second lock: %v", err)
	}
	release()
	release, err = Lock(path)
	if err != nil {
		t.Fatalf("the file that stays is no lock: %v", err)
	}
	release()
	if _, err := Lock(t.TempDir()); err == nil || errors.Is(err, ErrLocked) {
		t.Errorf("a folder in the way: %v", err)
	}
}

// A sweep that is killed cannot give the lock back; the system does.
func TestAKilledSweepLosesTheLock(t *testing.T) {
	if path := os.Getenv("DISK_GC_TEST_HOLDS_LOCK"); path != "" {
		if _, err := Lock(path); err != nil {
			t.Fatal(err)
		}
		fmt.Println("held")
		time.Sleep(time.Minute)
		return
	}
	path := filepath.Join(t.TempDir(), "lock")
	other := exec.Command(os.Args[0], "-test.run=^TestAKilledSweepLosesTheLock$")
	other.Env = append(os.Environ(), "DISK_GC_TEST_HOLDS_LOCK="+path)
	out, err := other.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := other.Start(); err != nil {
		t.Fatal(err)
	}
	if line, err := bufio.NewReader(out).ReadString('\n'); err != nil || line != "held\n" {
		t.Fatalf("the other sweep: %q, %v", line, err)
	}
	if _, err := Lock(path); !errors.Is(err, ErrLocked) {
		t.Errorf("while the other sweep runs: %v", err)
	}
	if err := other.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	_ = other.Wait()
	release, err := Lock(path)
	if err != nil {
		t.Fatalf("after the other sweep died: %v", err)
	}
	release()
}

func TestMeasureTellsAMissingFolderFromAnEmptyOne(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "empty/", "full/a", "full/sub/bb")
	if got := Measure(filepath.Join(parent, "none")); got.Place != cleanup.Missing {
		t.Errorf("missing: %+v", got)
	}
	if got := Measure(filepath.Join(parent, "full", "a")); got.Place != cleanup.Missing {
		t.Errorf("a file is no folder: %+v", got)
	}
	if got := Measure(filepath.Join(parent, "empty")); got.Place != cleanup.Present || !got.Newest.IsZero() {
		t.Errorf("empty: %+v", got)
	}
	day := time.Date(2026, 11, 13, 0, 0, 0, 0, time.UTC)
	for path, when := range map[string]time.Time{"full/a": day, "full/sub/bb": day.AddDate(0, 0, -1)} {
		if err := os.Chtimes(filepath.Join(parent, path), when, when); err != nil {
			t.Fatal(err)
		}
	}
	if got := Measure(filepath.Join(parent, "full")); got.Place != cleanup.Present || got.Bytes < int64(len("full/a")+len("full/sub/bb")) || !got.Newest.Equal(day) {
		t.Errorf("full: %+v", got)
	}
}
