//go:build unix

package logsink

import (
	"fmt"
	"os"
	"syscall"
)

// Owner is who a log file and its directories must belong to: a user ID.
type Owner = int

// CurrentOwner is this process's user.
func CurrentOwner() (Owner, error) { return os.Getuid(), nil }

// openFlags keeps an open from blocking on a FIFO or a device left in place
// of a log file.
func openFlags(flags int) int { return flags | syscall.O_NONBLOCK }

// checkDirectoryOwner requires a directory this user owns, and takes away
// any access the mode gives others. On macOS an ACL could reach past the
// mode bits, and its inheritable entries would pass to every file made in
// the directory (restrict).
func checkDirectoryOwner(dir *os.File, info os.FileInfo, _, name string, owner Owner) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.IsDir() || int64(stat.Uid) != int64(owner) {
		return fmt.Errorf("%s: directory owner or type is unsafe", name)
	}
	if err := restrict(dir, info.Mode(), 0o700); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// checkFileOwner requires a regular file this user owns.
func checkFileOwner(_ *os.File, info os.FileInfo, name string, owner Owner) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok || !info.Mode().IsRegular() || int64(stat.Uid) != int64(owner) {
		return fmt.Errorf("%s: file owner or type is unsafe", name)
	}
	return nil
}

// checkFileLinks refuses a second name for the file, and takes away any
// access the mode gives others.
func checkFileLinks(file *os.File, info os.FileInfo, name string, _ Owner) error {
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("%s: file owner or type is unsafe", name)
	}
	if stat.Nlink != 1 {
		return extraLinks
	}
	if err := restrict(file, info.Mode(), 0o600); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// lockSalt takes the salt lock without waiting. The lock goes when the file
// is closed.
func lockSalt(lock *os.File) error {
	return syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
}
