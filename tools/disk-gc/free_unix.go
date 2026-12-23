//go:build !windows

package main

import "syscall"

// diskFree says how much of the disk that holds path is free for this user.
func diskFree(path string) (free, total uint64, err error) {
	var stat syscall.Statfs_t
	if err := syscall.Statfs(path, &stat); err != nil {
		return 0, 0, err
	}
	block := uint64(stat.Bsize) //nolint:gosec // G115: a block size is positive
	return stat.Bavail * block, stat.Blocks * block, nil
}
