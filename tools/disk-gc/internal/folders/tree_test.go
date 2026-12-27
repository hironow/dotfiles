package folders

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
)

// Two tools can have the same version, and both go in one step.
func TestFoldersDeepBelowTheTreeGoAndComeBack(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "_tool/go/1.2.3/x", "_tool/node/1.2.3/y", "_tool/node/1.2.4/z")
	before := tree(t, parent)
	names := []string{"_tool/go/1.2.3", "_tool/node/1.2.3"}
	retired := retire(t, parent, names...)
	if got := retired.Moved(); !slices.Equal(got, names) {
		t.Errorf("moved %q", got)
	}
	if left := retired.PutBack(); len(left) != 0 {
		t.Errorf("left in the trash: %q", left)
	}
	wantTree(t, parent, before...)
	if err := retire(t, parent, names...).Delete(); err != nil {
		t.Fatal(err)
	}
	wantTree(t, parent, "_tool", "_tool/go", "_tool/node", "_tool/node/1.2.4", "_tool/node/1.2.4/z")
}

// The owner of a tree may put a link on the way at any moment. A sweep that
// runs as root must not follow it to the folders of somebody else.
func TestALinkOnTheWayLeadsNowhere(t *testing.T) {
	parent, elsewhere := t.TempDir(), t.TempDir()
	fill(t, elsewhere, "foo/precious", "old.log")
	opened := treeAt(t, parent)
	link(t, elsewhere, filepath.Join(parent, "work"))
	if retired, err := opened.Retire([]string{"work/foo"}); err == nil || len(retired.Moved()) != 0 {
		t.Errorf("moved %q, error %v", retired.Moved(), err)
	}
	if removed, err := opened.RemoveFiles([]string{"work/old.log"}); err == nil || len(removed) != 0 {
		t.Errorf("removed %q, error %v", removed, err)
	}
	if err := opened.Stamp("work/foo", "mark", time.Now()); err == nil {
		t.Error("wrote through the link")
	}
	if entries, err := opened.List("work"); err == nil {
		t.Errorf("listed %v", entries)
	}
	wantTree(t, elsewhere, "foo", "foo/precious", "old.log")
}

// A tree keeps to the folder that it opened, whatever is at the path later.
func TestATreeThatWasReplacedByALinkLeadsNowhere(t *testing.T) {
	parent, elsewhere := t.TempDir(), t.TempDir()
	fill(t, elsewhere, "cache/precious")
	fill(t, parent, "install/cache/x")
	opened := treeAt(t, filepath.Join(parent, "install"))
	if err := os.Rename(filepath.Join(parent, "install"), filepath.Join(parent, "moved")); err != nil {
		t.Skipf("this system keeps an open folder in its place: %v", err)
	}
	link(t, elsewhere, filepath.Join(parent, "install"))
	retired, err := opened.Retire([]string{"cache"})
	if err != nil {
		t.Fatal(err)
	}
	if err := retired.Delete(); err != nil {
		t.Fatal(err)
	}
	wantTree(t, elsewhere, "cache", "cache/precious")
	wantTree(t, filepath.Join(parent, "moved"))
}

// A runner may have its work folder on another disk.
func TestAFolderOfTheSameOwnerMayBeALink(t *testing.T) {
	parent, elsewhere := t.TempDir(), t.TempDir()
	fill(t, elsewhere, "foo/x")
	link(t, elsewhere, filepath.Join(parent, "_work"))
	work, err := treeAt(t, parent).Sub("_work")
	if err != nil {
		t.Fatal(err)
	}
	defer work.Close()
	retired, err := work.Retire([]string{"foo"})
	if err != nil {
		t.Fatal(err)
	}
	if err := retired.Delete(); err != nil {
		t.Fatal(err)
	}
	wantTree(t, elsewhere)
}

func TestListTellsFoldersFilesAndLinksApart(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "sub/folder/x", "sub/file")
	link(t, t.TempDir(), filepath.Join(parent, "sub", "link"))
	then := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	if err := os.Chtimes(filepath.Join(parent, "sub", "file"), then, then); err != nil {
		t.Fatal(err)
	}
	entries, err := treeAt(t, parent).List("sub")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]runner.Kind{}
	for _, e := range entries {
		got[e.Name] = e.Kind
		if e.Name == "file" && !e.Changed.Equal(then) {
			t.Errorf("changed %v", e.Changed)
		}
	}
	if len(got) != 3 || got["folder"] != runner.Folder || got["file"] != runner.File || got["link"] != runner.Link {
		t.Errorf("listed %v", got)
	}
	if entries, err := treeAt(t, parent).List("none"); err != nil || len(entries) != 0 {
		t.Errorf("a missing folder: %v, %v", entries, err)
	}
}

// Linux gives the names of a folder in no order that a person knows.
func TestAListComesInTheOrderOfTheNames(t *testing.T) {
	parent := t.TempDir()
	want := []string{"a", "b", "c", "d", "e", "f", "g", "h"}
	fill(t, parent, "d", "h", "a", "f", "c", "g", "b", "e")
	entries, err := treeAt(t, parent).List(".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name)
	}
	if !slices.Equal(names, want) {
		t.Errorf("listed %q", names)
	}
}

func TestFilesAreFoundAtAnyDepth(t *testing.T) {
	parent, elsewhere := t.TempDir(), t.TempDir()
	fill(t, elsewhere, "outside.log")
	fill(t, parent, "_diag/a.log", "_diag/pages/b.log", "_diag/empty/", "other/c.log")
	link(t, elsewhere, filepath.Join(parent, "_diag", "linked"))
	files, err := treeAt(t, parent).Files("_diag")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"_diag/a.log", "_diag/pages/b.log"}) {
		t.Errorf("found %q", names)
	}
}

func TestOnlyFilesAreRemoved(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "a.log", "b.log", "folder/")
	removed, err := treeAt(t, parent).RemoveFiles([]string{"a.log", "gone.log", "folder"})
	if err == nil || !slices.Equal(removed, []string{"a.log"}) {
		t.Errorf("removed %q, error %v", removed, err)
	}
	wantTree(t, parent, "b.log", "folder")
}

func TestAStampSaysWhenAWorkspaceWasUsed(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "foo/x")
	opened := treeAt(t, parent)
	if at, err := opened.Changed("foo/mark"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("a stamp that nobody made: %v, %v", at, err)
	}
	for _, now := range []time.Time{time.Date(2026, 5, 6, 7, 8, 9, 0, time.UTC), time.Date(2026, 5, 7, 7, 8, 9, 0, time.UTC)} {
		if err := opened.Stamp("foo", "mark", now); err != nil {
			t.Fatal(err)
		}
		if got, err := opened.Changed("foo/mark"); err != nil || !got.Equal(now) {
			t.Errorf("stamped at %v, want %v: %v", got, now, err)
		}
	}
	if err := opened.Stamp("none", "mark", time.Now()); err == nil {
		t.Error("stamped a workspace that does not exist")
	}
	wantTree(t, parent, "foo", "foo/mark", "foo/x")
}

func TestAFolderIsNoFile(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "file", "folder/x")
	link(t, t.TempDir(), filepath.Join(parent, "link"))
	opened := treeAt(t, parent)
	for name, want := range map[string]bool{"file": true, "folder": false, "link": false, "none": false} {
		if got := opened.HasFile(name); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// The links bin and externals of a runner hold absolute paths.
func TestWhereALinkLeads(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "bin.1/x", "bin.2/x", "plain/x")
	link(t, filepath.Join(parent, "bin.2"), filepath.Join(parent, "bin"))
	link(t, t.TempDir(), filepath.Join(parent, "outside"))
	opened := treeAt(t, parent)
	for name, want := range map[string]string{"bin": "bin.2", "outside": "", "plain": "", "none": ""} {
		if got := opened.LinkedTo(name); got != want {
			t.Errorf("%s leads to %q, want %q", name, got, want)
		}
	}
}

func TestWhichFolderHoldsAPath(t *testing.T) {
	parent, elsewhere := t.TempDir(), t.TempDir()
	fill(t, parent, "repo/repo/src/x", "other/x")
	link(t, parent, filepath.Join(elsewhere, "work"))
	opened := treeAt(t, parent)
	for path, want := range map[string]string{
		filepath.Join(parent, "repo"):                           "repo",
		filepath.Join(parent, "repo", "repo", "src"):            "repo",
		filepath.Join(parent, "repo", "gone", "already"):        "repo",
		filepath.Join(elsewhere, "work", "repo", "repo", "src"): "repo",
		filepath.Join(parent, "other", "..", "repo"):            "repo",
		filepath.Join(parent, "repository"):                     "",
		parent:                                                  "",
		elsewhere:                                               "",
	} {
		if got := opened.Holding(path); got != want {
			t.Errorf("%s lies in %q, want %q", path, got, want)
		}
	}
	work, err := Open(filepath.Join(elsewhere, "work"))
	if err != nil {
		t.Fatal(err)
	}
	defer work.Close()
	if got := work.Holding(filepath.Join(parent, "repo", "repo")); got != "repo" {
		t.Errorf("opened through a link: %q", got)
	}
}

func TestOneSweepHoldsATree(t *testing.T) {
	parent, other := t.TempDir(), t.TempDir()
	first, second := treeAt(t, parent), treeAt(t, parent)
	release, err := first.Lock()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := second.Lock(); !errors.Is(err, ErrLocked) {
		t.Errorf("a second sweep: %v", err)
	}
	releaseOther, err := treeAt(t, other).Lock()
	if err != nil {
		t.Fatalf("another tree: %v", err)
	}
	releaseOther()
	release()
	release, err = second.Lock()
	if err != nil {
		t.Fatalf("after the first sweep: %v", err)
	}
	release()
}

func TestEachRetirementHasItsOwnPlaceInTheTrash(t *testing.T) {
	parent := t.TempDir()
	fill(t, parent, "cache/1")
	retire(t, parent, "cache")
	fill(t, parent, "cache/2")
	second := retire(t, parent, "cache")
	if left := second.PutBack(); len(left) != 0 {
		t.Fatalf("left in the trash: %q", left)
	}
	if got := strings.Join(tree(t, filepath.Join(parent, "cache")), " "); got != "2" {
		t.Errorf("the second one came back with %q", got)
	}
	if got := strings.Join(tree(t, filepath.Join(parent, cleanup.Trash)), " "); !strings.HasSuffix(got, "/cache/1") {
		t.Errorf("the trash now holds %q", got)
	}
}
