package system

import (
	"errors"
	"syscall"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// errorSharingViolation is ERROR_SHARING_VIOLATION: another process has the
// file open and does not share it.
const errorSharingViolation = syscall.Errno(32)

// lockFile opens the file and shares it with nobody: when the process ends in
// any way, the system closes it, and the file that stays holds nothing.
func lockFile(path string) (release func(), err error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	const shareNothing = 0
	file, err := syscall.CreateFile(name, syscall.GENERIC_READ|syscall.GENERIC_WRITE, shareNothing, nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if errors.Is(err, errorSharingViolation) {
		return nil, port.ErrLocked
	}
	if err != nil {
		return nil, err
	}
	return func() { _ = syscall.CloseHandle(file) }, nil
}
