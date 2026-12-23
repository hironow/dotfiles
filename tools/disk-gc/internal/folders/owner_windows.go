package folders

import (
	"io/fs"
	"os"
)

// owner is nothing on Windows: a sweep there runs as the user whose folders it
// deletes, and a new folder takes the access rights of the one that it is in.
type owner struct{}

func ownerOf(fs.FileInfo) owner { return owner{} }

func (owner) same(owner) bool { return true }

// Owner is the ID of the user that the tree belongs to. Windows has no number
// for it.
func (*Tree) Owner() int { return -1 }

func (owner) take(*os.File) error { return nil }
