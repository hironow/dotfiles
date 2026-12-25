package system

import (
	"errors"
	"syscall"
	"unsafe"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// PersistedEnv reads the environment that Windows keeps in the registry.
type PersistedEnv struct{}

// longestValue is the most that Windows allows for a variable.
const longestValue = 32767

// Get reads a value as it is stored: a %NAME% in it stays.
func (PersistedEnv) Get(scope port.Scope, name string) (value string, set bool, err error) {
	place := map[port.Scope]struct {
		root   syscall.Handle
		folder string
	}{
		port.User:    {syscall.HKEY_CURRENT_USER, "Environment"},
		port.Machine: {syscall.HKEY_LOCAL_MACHINE, `SYSTEM\CurrentControlSet\Control\Session Manager\Environment`},
	}[scope]
	folder, err := syscall.UTF16PtrFromString(place.folder)
	if err != nil {
		return "", false, err
	}
	variable, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return "", false, err
	}
	var key syscall.Handle
	if err := syscall.RegOpenKeyEx(place.root, folder, 0, syscall.KEY_READ, &key); err != nil {
		return "", false, err
	}
	defer func() { _ = syscall.RegCloseKey(key) }()
	var text [longestValue + 1]uint16
	size := uint32(unsafe.Sizeof(text))
	err = syscall.RegQueryValueEx(key, variable, nil, nil, (*byte)(unsafe.Pointer(&text)), &size) //nolint:gosec // G103: the call takes the buffer as bytes.
	if errors.Is(err, syscall.ERROR_FILE_NOT_FOUND) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return syscall.UTF16ToString(text[:]), true, nil
}
