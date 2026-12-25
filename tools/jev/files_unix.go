//go:build !windows

package main

import (
	"fmt"
	"os"
	"syscall"

	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
)

// Private is the 0600 rule: the user owns the file, and no one else may read
// or rewrite it.
func (files) Private(path string) (bool, error) {
	info, err := os.Stat(path)
	if err != nil {
		return false, fmt.Errorf("%w: %w", errNoPermissions, err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false, errNoPermissions
	}
	return keyfile.POSIXPrivate(int(stat.Uid), os.Getuid(), uint32(info.Mode().Perm())), nil
}

// ACL has no meaning here; the POSIX rule is the whole answer.
func (files) ACL(path string) (string, string, keyfile.DACL, error) {
	return "", "", keyfile.DACL{}, errNoPermissions
}
