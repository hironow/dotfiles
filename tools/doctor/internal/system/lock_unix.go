//go:build !windows

package system

import (
	"errors"
	"os"
	"syscall"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// lockFile locks the open file, not its name: when the process ends in any
// way, the system lets go, and the file that stays holds nothing.
func lockFile(path string) (release func(), err error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600) //nolint:gosec // G304: a fixed name in an agent home.
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, port.ErrLocked
		}
		return nil, err
	}
	return func() { _ = file.Close() }, nil
}
