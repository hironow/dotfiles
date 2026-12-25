//go:build windows

package releasestore

import (
	"errors"
	"fmt"
	"syscall"
)

// errorPrivilegeNotHeld is ERROR_PRIVILEGE_NOT_HELD: making a symlink needs
// Developer Mode or an elevated process.
const errorPrivilegeNotHeld = syscall.Errno(1314)

// symlinkRefusal explains the one failure a machine can be set up to avoid.
// A home that cannot hold the stable link is not wired at all: its
// registrations stay as they are, and this error is what sync and doctor
// report.
func symlinkRefusal(err error) error {
	if errors.Is(err, errorPrivilegeNotHeld) {
		return fmt.Errorf("this machine cannot make a symlink, so it is not wired: turn on Developer Mode (Settings, For developers) and sync again: %w", err)
	}
	return err
}
