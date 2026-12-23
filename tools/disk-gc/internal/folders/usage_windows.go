package folders

import "io/fs"

type usage struct{}

// of is the size of a file. How much of the disk it takes, and whether it has
// a second name, Windows tells only to a program that opens the file, and a
// cache holds hundreds of thousands of them.
func (usage) of(info fs.FileInfo) int64 {
	if !info.Mode().IsRegular() {
		return 0
	}
	return info.Size()
}
