package system

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"

	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
)

// Folders is this machine's disk.
type Folders struct{}

func (Folders) ReadFile(path string) ([]byte, error) {
	text, err := os.ReadFile(path) //nolint:gosec // G304: a fixed name below the user's home or the checkout.
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return text, err
}

func (Folders) WriteFile(path string, text []byte) error {
	draft, err := os.CreateTemp(filepath.Dir(path), filepath.Base(path)+".*.new")
	if err != nil {
		return err
	}
	_, err = draft.Write(text)
	if old, errOld := os.Stat(path); errOld == nil {
		err = errors.Join(err, draft.Chmod(old.Mode().Perm()))
	}
	// The rename must not reach the disk before the text does.
	err = errors.Join(err, draft.Sync(), draft.Close())
	if err == nil {
		err = os.Rename(draft.Name(), path)
	}
	if err != nil {
		return errors.Join(err, os.Remove(draft.Name()))
	}
	return nil
}

func (Folders) List(path string) ([]string, error) {
	entries, err := os.ReadDir(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names, err
}

func (Folders) KindOf(path string) (skills.Kind, error) {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return skills.Nothing, nil
	case err != nil:
		return skills.Nothing, err
	case info.Mode()&fs.ModeSymlink != 0:
		return skills.Link, nil
	}
	// A junction of Windows is neither a link nor a folder until it is followed.
	if info, err = os.Stat(path); err != nil {
		return skills.File, nil //nolint:nilerr // something stands there, and it is no folder.
	}
	return folderOrFile(info), nil
}

func (Folders) LeadsTo(path string) (skills.Kind, error) {
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return skills.Nothing, nil
	}
	if err != nil {
		return skills.Nothing, err
	}
	return folderOrFile(info), nil
}

func folderOrFile(info fs.FileInfo) skills.Kind {
	if info.IsDir() {
		return skills.Folder
	}
	return skills.File
}

func (Folders) SameFolder(a, b string) bool {
	one, errA := os.Stat(a)
	other, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(one, other)
}

func (Folders) Fingerprint(path string) (string, error) {
	files, err := filesUnder(path)
	if err != nil {
		return "", err
	}
	digest := sha256.New()
	for _, name := range skills.FingerprintOrder(files, runtime.GOOS == "windows") {
		native := filepath.FromSlash(name)
		digest.Write([]byte(native))
		digest.Write([]byte{0})
		if err := pour(filepath.Join(path, native), digest); err != nil {
			return "", err
		}
		digest.Write([]byte{0})
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

// filesUnder lists every file below a folder as a slash path, and follows
// links, as Copy does.
func filesUnder(root string) ([]string, error) {
	var files []string
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		info, err := os.Stat(filepath.Join(root, entry.Name()))
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			files = append(files, entry.Name())
			continue
		}
		below, err := filesUnder(filepath.Join(root, entry.Name()))
		if err != nil {
			return nil, err
		}
		for _, name := range below {
			files = append(files, entry.Name()+"/"+name)
		}
	}
	return files, nil
}

func pour(path string, into io.Writer) error {
	file, err := os.Open(path) //nolint:gosec // G304: a file of a skill below the user's home.
	if err != nil {
		return err
	}
	_, err = io.Copy(into, file)
	return errors.Join(err, file.Close())
}

func (Folders) MakeFolder(path string) error { return os.MkdirAll(path, 0o750) }

func (f Folders) Copy(from, to string) error {
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return copyFile(from, to, info.Mode().Perm())
	}
	if err := os.Mkdir(to, 0o750); err != nil {
		return err
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if err := f.Copy(filepath.Join(from, entry.Name()), filepath.Join(to, entry.Name())); err != nil {
			return err
		}
	}
	return nil
}

func copyFile(from, to string, mode fs.FileMode) error {
	copied, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode|0o600) //nolint:gosec // G304: a file of a skill below the user's home.
	if err != nil {
		return err
	}
	return errors.Join(pour(from, copied), copied.Close())
}

func (Folders) Link(target, path string) error { return os.Symlink(filepath.FromSlash(target), path) }

func (Folders) Rename(from, to string) error {
	if _, err := os.Lstat(to); !errors.Is(err, fs.ErrNotExist) {
		return errors.Join(&fs.PathError{Op: "rename", Path: to, Err: fs.ErrExist}, err)
	}
	return os.Rename(from, to)
}

func (Folders) Remove(path string) error { return os.RemoveAll(path) }

func (Folders) RemoveEmpty(path string) error { return os.Remove(path) }

func (Folders) RemoveBelow(folder, name string) error {
	return below(folder, func(root *os.Root) error { return root.RemoveAll(name) })
}

func (Folders) RemoveEmptyBelow(folder, name string) error {
	return below(folder, func(root *os.Root) error { return root.Remove(name) })
}

// below opens a folder for a removal that cannot leave it. os.Root checks each
// link when it comes to it, a junction of Windows too, and refuses every
// absolute one.
func below(folder string, remove func(*os.Root) error) error {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	return errors.Join(remove(root), root.Close())
}

func (Folders) Lock(path string) (release func(), err error) { return lockFile(path) }
