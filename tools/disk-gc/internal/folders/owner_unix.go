//go:build !windows

package folders

import (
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

// take gives an open folder that root made to the owner of the tree. Another
// user cannot give a folder away, and has no need to.
func (o owner) take(dir *os.File) error {
	if os.Geteuid() != 0 {
		return nil
	}
	return dir.Chown(o.user, o.group)
}
