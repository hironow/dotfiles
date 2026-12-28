package system_test

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

var _ port.Folders = system.Folders{}

var disk system.Folders

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// tree writes files, given by their slash paths, below a new folder.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, text := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		must(t, os.MkdirAll(filepath.Dir(path), 0o755))
		must(t, os.WriteFile(path, []byte(text), 0o644))
	}
	return root
}

func link(t *testing.T, target, path string) {
	t.Helper()
	if err := os.Symlink(target, path); err != nil {
		t.Skipf("this host makes no symbolic links: %v", err)
	}
}

var skill = map[string]string{
	"SKILL.md": "# v1\n", "b/Z.md": "z", "B.md": "upper", "a b/x": "x", "b/.DS_Store": "no", "b-c.md": "dash",
}

// The marks were taken by the Python version of this tool: with another
// value here, every copy on the machines without links would look edited.
func TestTheFingerprintIsTheOneInTheRecordsOnTheMachines(t *testing.T) {
	wanted := "b715d7bf8fdbf741baede4b3dae55ac94c507d1f43e233b83516cc00c9033a29"
	if runtime.GOOS == "windows" {
		wanted = "effc34799cb262daefa4bb3008995c6c62b1285b3e2d504a625861af7b29ce26"
	}
	if got, err := disk.Fingerprint(tree(t, skill)); err != nil || got != wanted {
		t.Errorf("the mark is %s (%v), want %s", got, err, wanted)
	}
	if _, err := disk.Fingerprint(filepath.Join(t.TempDir(), "gone")); err == nil {
		t.Error("a folder that is not there has a mark")
	}
}

func TestTheFingerprintSeesAFileThatBecameAFolder(t *testing.T) {
	one, errOne := disk.Fingerprint(tree(t, map[string]string{"SKILL.md": "x", "notes": "text"}))
	two, errTwo := disk.Fingerprint(tree(t, map[string]string{"SKILL.md": "x", "notes/local.md": "text"}))
	if errOne != nil || errTwo != nil || one == two {
		t.Errorf("%s and %s (%v, %v)", one, two, errOne, errTwo)
	}
}

func TestACopyHasTheMarkOfWhatItCopied(t *testing.T) {
	from := tree(t, skill)
	to := filepath.Join(t.TempDir(), "copy")
	must(t, disk.Copy(from, to))
	original, _ := disk.Fingerprint(from)
	if got, err := disk.Fingerprint(to); err != nil || got != original {
		t.Errorf("the copy has the mark %s (%v), want %s", got, err, original)
	}
	if err := disk.Copy(from, to); err == nil {
		t.Error("it copied over what stands there")
	}
	if err := disk.Copy(filepath.Join(from, "gone"), filepath.Join(to, "new")); err == nil {
		t.Error("it copied what is not there")
	}
}

func TestACopyKeepsAProgramRunnableAndHoldsNoLink(t *testing.T) {
	outside := tree(t, map[string]string{"run.sh": "#!/bin/sh\n"})
	must(t, os.Chmod(filepath.Join(outside, "run.sh"), 0o755))
	from := t.TempDir()
	link(t, outside, filepath.Join(from, "scripts"))
	to := filepath.Join(t.TempDir(), "copy")
	must(t, disk.Copy(from, to))
	if kind, err := disk.KindOf(filepath.Join(to, "scripts")); kind != skills.Folder || err != nil {
		t.Errorf("the link became a %v (%v)", kind, err)
	}
	info, err := os.Stat(filepath.Join(to, "scripts", "run.sh"))
	must(t, err)
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o100 == 0 {
		t.Errorf("the program has the mode %v", info.Mode())
	}
	one, _ := disk.Fingerprint(from)
	if two, err := disk.Fingerprint(to); err != nil || one != two {
		t.Errorf("the marks are %s and %s (%v)", one, two, err)
	}
}

func TestKindOfDoesNotFollowALink(t *testing.T) {
	root := tree(t, map[string]string{"folder/x": "", "file": ""})
	for name, wanted := range map[string]skills.Kind{"folder": skills.Folder, "file": skills.File, "gone": skills.Nothing, "gone/below": skills.Nothing} {
		if got, err := disk.KindOf(filepath.Join(root, filepath.FromSlash(name))); got != wanted || err != nil {
			t.Errorf("%s is a %v (%v)", name, got, err)
		}
	}
	link(t, "folder", filepath.Join(root, "to-folder"))
	link(t, "file", filepath.Join(root, "to-file"))
	link(t, "gone", filepath.Join(root, "to-nothing"))
	for name, behind := range map[string]skills.Kind{
		"to-folder": skills.Folder, "to-file": skills.File, "to-nothing": skills.Nothing,
		"folder": skills.Folder, "file": skills.File, "gone": skills.Nothing,
	} {
		path := filepath.Join(root, name)
		if got, err := disk.KindOf(path); strings.HasPrefix(name, "to-") && (got != skills.Link || err != nil) {
			t.Errorf("%s is a %v (%v)", name, got, err)
		}
		if got, err := disk.LeadsTo(path); got != behind || err != nil {
			t.Errorf("%s leads to a %v (%v), want %v", name, got, err, behind)
		}
	}
	if !disk.SameFolder(filepath.Join(root, "folder"), filepath.Join(root, "to-folder")) {
		t.Error("the link does not lead to the folder")
	}
	if disk.SameFolder(filepath.Join(root, "gone"), filepath.Join(root, "to-nothing")) {
		t.Error("two paths to nothing are no folder")
	}
}

func TestRemoveNeverFollowsALink(t *testing.T) {
	root := tree(t, map[string]string{"store/review/SKILL.md": "x"})
	must(t, disk.Link("store/review", filepath.Join(root, "probe")))
	must(t, disk.Remove(filepath.Join(root, "probe")))
	if _, err := os.Stat(filepath.Join(root, "store", "review", "SKILL.md")); err != nil {
		t.Errorf("it removed what the link leads to: %v", err)
	}
	must(t, disk.Remove(filepath.Join(root, "store")))
	if names, err := disk.List(root); len(names) != 0 || err != nil {
		t.Errorf("left: %q (%v)", names, err)
	}
}

func TestARemovalBelowAFolderNeverLeavesIt(t *testing.T) {
	root := tree(t, map[string]string{"out/codex/x": "", "in/20/codex/x": "", "in/20/keep/x": ""})
	in, out := filepath.Join(root, "in"), filepath.Join(root, "out")
	must(t, os.MkdirAll(filepath.Join(out, "empty"), 0o755))
	must(t, os.MkdirAll(filepath.Join(in, "20", "empty"), 0o755))
	link(t, out, filepath.Join(in, "linked"))
	link(t, filepath.Join(out, "codex"), filepath.Join(in, "20", "last"))
	link(t, out, filepath.Join(in, "20", "scope"))
	link(t, in, filepath.Join(root, "alias"))
	for _, name := range []string{"linked/codex", "../out/codex"} {
		if err := disk.RemoveBelow(in, name); err == nil {
			t.Errorf("it removed %s", name)
		}
	}
	for _, name := range []string{"linked/empty", "../out/empty", "20/keep"} {
		if err := disk.RemoveEmptyBelow(in, name); err == nil {
			t.Errorf("it removed %s", name)
		}
	}
	alias := filepath.Join(root, "alias")
	must(t, errors.Join(
		disk.RemoveBelow(alias, "20/codex"), disk.RemoveBelow(alias, "20/last"), disk.RemoveBelow(alias, "20/gone/x"),
		disk.RemoveEmptyBelow(alias, "20/empty"), disk.RemoveEmptyBelow(alias, "20/scope"),
	))
	for folder, wanted := range map[string][]string{
		out: {"codex", "empty"}, filepath.Join(out, "codex"): {"x"}, filepath.Join(in, "20"): {"keep"},
	} {
		if names, err := disk.List(folder); err != nil || !slices.Equal(names, wanted) {
			t.Errorf("%s holds %q (%v), want %q", filepath.Base(folder), names, err, wanted)
		}
	}
	if err := disk.RemoveBelow(filepath.Join(root, "gone"), "x"); err == nil {
		t.Error("it removed something below a folder that is not there")
	}
}

func TestRenameNeverReplaces(t *testing.T) {
	root := tree(t, map[string]string{"a/x": "a", "b/x": "b", "file": ""})
	a, b := filepath.Join(root, "a"), filepath.Join(root, "b")
	for _, to := range []string{b, filepath.Join(root, "file")} {
		if err := disk.Rename(a, to); !errors.Is(err, os.ErrExist) {
			t.Errorf("rename to %s said %v", to, err)
		}
	}
	must(t, os.RemoveAll(b))
	must(t, disk.Rename(a, b))
	if names, err := disk.List(root); err != nil || !slices.Equal(names, []string{"b", "file"}) {
		t.Errorf("there are %q (%v)", names, err)
	}
}

func TestReadFileAndWriteFile(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "record.json")
	if text, err := disk.ReadFile(path); text != nil || err != nil {
		t.Errorf("no file reads as %q (%v)", text, err)
	}
	for _, text := range []string{"one", "two"} {
		must(t, disk.WriteFile(path, []byte(text)))
		if got, err := disk.ReadFile(path); string(got) != text || err != nil {
			t.Errorf("read %q (%v)", got, err)
		}
	}
	if _, err := disk.ReadFile(root); err == nil {
		t.Error("a folder was read as a file")
	}
	// A name that a folder holds cannot be replaced, and no draft stays.
	must(t, os.Mkdir(filepath.Join(root, "taken"), 0o755))
	must(t, os.WriteFile(filepath.Join(root, "taken", "x"), nil, 0o644))
	if err := disk.WriteFile(filepath.Join(root, "taken"), nil); err == nil {
		t.Error("a file replaced a folder")
	}
	if names, err := disk.List(root); err != nil || !slices.Equal(names, []string{"record.json", "taken"}) {
		t.Errorf("there are %q (%v)", names, err)
	}
	if err := disk.WriteFile(filepath.Join(root, "gone", "x"), nil); err == nil {
		t.Error("it wrote into a folder that is not there")
	}
	if names, err := disk.List(filepath.Join(root, "gone")); names != nil || err != nil {
		t.Errorf("no folder lists %q (%v)", names, err)
	}
}

func TestWriteFileKeepsTheModeOfTheFileItReplaces(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such modes")
	}
	path := filepath.Join(t.TempDir(), "declaration.json")
	mode := func() os.FileMode {
		info, err := os.Stat(path)
		must(t, err)
		return info.Mode().Perm()
	}
	must(t, disk.WriteFile(path, []byte("one")))
	if got := mode(); got != 0o600 {
		t.Errorf("a new file has the mode %v", got)
	}
	must(t, os.Chmod(path, 0o644))
	must(t, disk.WriteFile(path, []byte("two")))
	if got := mode(); got != 0o644 {
		t.Errorf("the file that was there has the mode %v now", got)
	}
}

func TestTheLockIsHeldOnceAndLetsGo(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lock")
	release, err := disk.Lock(path)
	must(t, err)
	if _, err := disk.Lock(path); !errors.Is(err, port.ErrLocked) {
		t.Errorf("a second run got %v", err)
	}
	release()
	release, err = disk.Lock(path)
	must(t, err)
	release()
	if _, err := disk.Lock(filepath.Join(t.TempDir(), "gone", "lock")); err == nil || errors.Is(err, port.ErrLocked) {
		t.Errorf("a lock in no folder got %v", err)
	}
}
