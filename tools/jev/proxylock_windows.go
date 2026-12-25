//go:build windows

package main

import (
	"os"
	"path/filepath"
	"syscall"
)

// Lock takes the launch lock by opening a file that is never removed and
// sharing none of it. A second launch's open is refused with
// ERROR_SHARING_VIOLATION while this one holds the handle, and the system
// closes the handle when this process ends, however it ends, so a launch that
// is killed leaves the next one nothing to clear. The file staying behind is
// what makes that work: it is the thing being locked, not the lock itself.
func (proxyHost) Lock(path string) (func(), bool) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil { //nolint:gosec // G703: the launcher's own state directory under the user's home.
		return func() {}, false
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return func() {}, false
	}
	handle, err := syscall.CreateFile(name,
		syscall.GENERIC_READ|syscall.GENERIC_WRITE,
		0,
		nil, syscall.OPEN_ALWAYS, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		return func() {}, false
	}
	file := os.NewFile(uintptr(handle), path)
	return func() { file.Close() }, true
}
