package releasestore

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

func TestADiskSaysWhatIsThere(t *testing.T) {
	directory, disk := t.TempDir(), Disk{}
	file, link := filepath.Join(directory, "file"), filepath.Join(directory, "link")
	mustWrite(t, file, []byte("text"))
	if err := disk.Link(link, filepath.Join(directory, "nowhere")); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]struct {
		entry  switchjournal.Entry
		target string
	}{
		file:                               {switchjournal.RegularFile, ""},
		link:                               {switchjournal.Symlink, filepath.Join(directory, "nowhere")},
		directory:                          {switchjournal.Other, ""},
		filepath.Join(directory, "a"):      {switchjournal.Nothing, ""},
		filepath.Join(directory, "a", "b"): {switchjournal.Nothing, ""},
	} {
		if entry, target, err := disk.Entry(path); err != nil || entry != want.entry || target != want.target {
			t.Errorf("%s: %q, %q, %v, want %+v", path, entry, target, err, want)
		}
	}
	if data, err := disk.Read(file); err != nil || string(data) != "text" {
		t.Errorf("%q, %v", data, err)
	}
	if data, err := disk.Read(filepath.Join(directory, "a")); err != nil || data != nil {
		t.Errorf("a file that is not there: %v, %v", data, err)
	}
	if _, err := disk.Read(directory); err == nil {
		t.Error("a directory was read as a file")
	}
	if names, err := disk.Names(directory); err != nil || !slices.Equal(names, []string{"file", "link"}) {
		t.Errorf("%v, %v", names, err)
	}
	if names, err := disk.Names(filepath.Join(directory, "a")); err != nil || len(names) != 0 {
		t.Errorf("the names in no directory: %v, %v", names, err)
	}
}

func TestADiskReplacesAWholeFile(t *testing.T) {
	directory, disk := t.TempDir(), Disk{}
	path := filepath.Join(directory, "a", "b", "file")
	modes := func(paths ...string) (all []os.FileMode) {
		for _, path := range paths {
			info, err := os.Stat(path)
			if err != nil {
				t.Fatal(err)
			}
			all = append(all, info.Mode().Perm())
		}
		return all
	}
	for _, text := range []string{"first", ""} {
		if err := disk.Replace(path, []byte(text)); err != nil {
			t.Fatal(err)
		}
		if data, err := disk.Read(path); err != nil || data == nil || string(data) != text {
			t.Errorf("%q, %v, want %q", data, err, text)
		}
	}
	if got := modes(filepath.Dir(path), path); runtime.GOOS != "windows" && !slices.Equal(got, []os.FileMode{0o700, 0o600}) {
		t.Errorf("a new file and its directory: %v", got)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := disk.Replace(path, []byte("again")); err != nil {
		t.Fatal(err)
	}
	if got := modes(path)[0]; runtime.GOOS != "windows" && got != 0o644 {
		t.Errorf("the mode became %v", got)
	}
	if names := entryNames(t, filepath.Dir(path)); !slices.Equal(names, []string{"file"}) {
		t.Errorf("left beside the file: %v", names)
	}
	if err := disk.Replace(filepath.Join(path, "under-a-file"), nil); err == nil {
		t.Error("a file was a directory")
	}

	if err := disk.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := disk.Remove(path); err == nil {
		t.Error("a file that is not there was removed")
	}
}

func TestADiskPointsALinkAnywhere(t *testing.T) {
	directory, disk := t.TempDir(), Disk{}
	link := filepath.Join(directory, "current", "claude", linkName())
	for _, target := range []string{filepath.Join(directory, "gone"), directory} {
		if err := disk.Link(link, target); err != nil {
			t.Fatal(err)
		}
		if _, got, err := disk.Entry(link); err != nil || got != target {
			t.Errorf("%q, %v, want %q", got, err, target)
		}
	}
	if names := entryNames(t, filepath.Dir(link)); len(names) != 1 {
		t.Errorf("left beside the link: %v", names)
	}
}

func testStore(t *testing.T) Store {
	t.Helper()
	return Store{root: t.TempDir(), state: t.TempDir(), progress: io.Discard}
}

func TestAStoreNamesTheReleaseOfAHome(t *testing.T) {
	store := testStore(t)
	one := release(t, store.root, "0123456789abcdef")
	if _, err := store.Linked("claude"); err == nil {
		t.Error("a home without a link names a release")
	}
	if err := store.Switch("claude", one); err != nil {
		t.Fatal(err)
	}
	linked, err := store.Linked("claude")
	digest, hashErr := fileSHA256(one)
	if want := (switchjournal.Release{Path: one, ID: "0123456789abcdef", SHA256: digest}); err != nil || hashErr != nil || linked != want {
		t.Errorf("%+v, %v, want %+v", linked, err, want)
	}
	// What it is asked to run is no program.
	if store.SelfTest("claude") == nil {
		t.Error("the selftest of a file that does not run passed")
	}

	outside := filepath.Join(t.TempDir(), linkName())
	mustWrite(t, outside, []byte("release"))
	if store.Switch("claude", outside) == nil {
		t.Error("a home was switched to no release")
	}
	if err := (Disk{}).Link(store.Place().Link("codex"), outside); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Linked("codex"); err == nil {
		t.Error("a link to no release names one")
	}
}

func TestAStoreIsWhereTheUsersDirectoriesAre(t *testing.T) {
	data, state := t.TempDir(), t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	t.Setenv("XDG_STATE_HOME", state)
	store, err := Open(io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	want := switchjournal.Place{
		OS: runtime.GOOS, Binary: linkName(),
		Data: filepath.Join(data, "dotfiles", "agent-hooks"), State: filepath.Join(state, "dotfiles", "agent-hooks"),
	}
	if store.Place() != want {
		t.Errorf("%+v, want %+v", store.Place(), want)
	}
	unlock, err := store.Lock()
	if err != nil {
		t.Fatal(err)
	}
	unlock()
	if unlock, err = store.Lock(); err != nil {
		t.Fatalf("the lock was not given up: %v", err)
	}
	unlock()
}

func TestTheReleasesAreHeldAndDeleted(t *testing.T) {
	store := testStore(t)
	if names, unhold, err := store.Hold(); err != nil || len(names) != 0 {
		t.Errorf("no releases yet: %v, %v", names, err)
	} else {
		unhold()
	}
	one, two := release(t, store.root, "0123456789abcdef"), release(t, store.root, "fedcba9876543210")
	releases := filepath.Join(store.root, "releases")
	mustWrite(t, filepath.Join(releases, "a-file"), nil)
	if err := os.Symlink(filepath.Dir(one), filepath.Join(releases, "1111111111111111")); err != nil {
		t.Fatal(err)
	}
	names, unhold, err := store.Hold()
	if err != nil || !slices.Equal(names, []string{"0123456789abcdef", "fedcba9876543210"}) {
		t.Fatalf("%v, %v", names, err)
	}
	if err := store.Delete("0123456789abcdef"); err != nil {
		t.Error(err)
	}
	unhold()
	names, unhold, err = store.Hold() // and it was given up
	if err != nil || !slices.Equal(names, []string{"fedcba9876543210"}) {
		t.Fatalf("%v, %v", names, err)
	}
	unhold()
	if _, err := os.Stat(two); err != nil {
		t.Error(err)
	}
}

func TestAReleasesDirectoryThatIsALinkIsRefused(t *testing.T) {
	store := testStore(t)
	elsewhere := t.TempDir()
	if err := os.Symlink(elsewhere, filepath.Join(store.root, "releases")); err != nil {
		t.Fatal(err)
	}
	if _, _, err := store.Hold(); err == nil {
		t.Error("gc would find every release unused")
	}
}

func TestEveryTargetOfALinkIsNamed(t *testing.T) {
	store, disk := testStore(t), Disk{}
	if targets, err := store.Links(); err != nil || len(targets) != 0 {
		t.Errorf("no homes yet: %v, %v", targets, err)
	}
	one := release(t, store.root, "0123456789abcdef")
	detour := filepath.Join(t.TempDir(), "detour")
	gone := filepath.Join(store.root, "releases", "fedcba9876543210", linkName())
	for path, target := range map[string]string{
		store.Place().Link("claude"): detour,
		detour:                       one,
		store.Place().Link("codex"):  gone,
	} {
		if err := disk.Link(path, target); err != nil {
			t.Fatal(err)
		}
	}
	current := filepath.Join(store.root, "current")
	mustMkdir(t, filepath.Join(current, "work-a"))
	mustWrite(t, filepath.Join(current, "a-file"), nil)

	targets, err := store.Links()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{detour, one, gone} {
		if !slices.Contains(targets, want) {
			t.Errorf("%v does not name %s", targets, want)
		}
	}
	// What is no link may be a home's own copy of a release.
	mustWrite(t, store.Place().Link("work-a"), []byte("release"))
	if _, err := store.Links(); err == nil {
		t.Error("a file in a link's place was passed over")
	}
}
