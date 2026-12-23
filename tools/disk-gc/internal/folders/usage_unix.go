//go:build !windows

package folders

import (
	"io/fs"
	"syscall"
)

// usage remembers which files with several names were counted.
type usage map[fileID]bool

type fileID struct{ device, inode uint64 }

// of is the space that a file or a folder takes, as du counts it.
func (u usage) of(info fs.FileInfo) int64 {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return info.Size()
	}
	if !info.IsDir() && stat.Nlink > 1 {
		id := fileID{device: uint64(stat.Dev), inode: stat.Ino} //nolint:unconvert,gosec // macOS has an int32 here
		if u[id] {
			return 0
		}
		u[id] = true
	}
	return stat.Blocks * 512
}
