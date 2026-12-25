//go:build !windows

package releasestore

import (
	"os"
	"time"
)

// renameWhenFree has nothing to wait for off Windows: a file that a program
// has open can be renamed, and so can its directory.
func renameWhenFree(oldpath, newpath string, _ time.Duration) error {
	return os.Rename(oldpath, newpath)
}
