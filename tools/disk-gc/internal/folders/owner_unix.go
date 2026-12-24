//go:build !windows

package folders

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"syscall"
)

// owner is the user, and the group, that a folder belongs to.
type owner struct{ user, group int }

func ownerOf(info fs.FileInfo) owner {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return owner{user: -1, group: -1}
	}
	return owner{user: int(stat.Uid), group: int(stat.Gid)}
}

func (o owner) same(other owner) bool { return o.user == other.user }

// Owner is the ID of the user that the tree belongs to.
func (t *Tree) Owner() int { return t.owner.user }

// handOver gives a folder that root just made to the owner of the tree. Another
// user cannot give a folder away, and has no need to.
func (t *Tree) handOver(name string) error {
	if os.Geteuid() != 0 {
		return nil
	}
	dir, err := t.openNew(name)
	if err != nil {
		return err
	}
	defer dir.Close() //nolint:errcheck // nothing was written through it
	return dir.Chown(t.owner.user, t.owner.group)
}

// openNew opens a folder that was just made. The owner of the tree can put
// something else in its place at any moment, such as a link to a file of root.
// Only an empty folder is opened.
func (t *Tree) openNew(name string) (*os.File, error) {
	dir, err := t.root.OpenFile(name, os.O_RDONLY|syscall.O_DIRECTORY, 0)
	if err != nil {
		return nil, err
	}
	if _, err := dir.Readdirnames(1); !errors.Is(err, io.EOF) {
		_ = dir.Close()
		return nil, errors.Join(fmt.Errorf("%s is not the empty folder that was made", t.join(name)), err)
	}
	return dir, nil
}
