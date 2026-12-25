//go:build !windows

package releasestore

// symlinkRefusal has nothing to add off Windows: every supported system
// makes a symlink without a privilege of its own.
func symlinkRefusal(err error) error { return err }
