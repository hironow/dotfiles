package main

import (
	"errors"
	"syscall"
	"unsafe"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
)

// systemProcesses takes one snapshot of the processes of this machine. Windows
// has no program that prints them with their parent, and a sweep must not wait
// for a shell: the answer decides whether anything is deleted at all.
func systemProcesses(programs) runner.Snapshot {
	snapshot, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return runner.Snapshot{}
	}
	defer syscall.CloseHandle(snapshot) //nolint:errcheck // nothing was written through it
	var found []runner.Process
	entry := syscall.ProcessEntry32{}
	entry.Size = uint32(unsafe.Sizeof(entry))
	err = syscall.Process32First(snapshot, &entry)
	for ; err == nil; err = syscall.Process32Next(snapshot, &entry) {
		found = append(found, runner.Process{
			ID:     int(entry.ProcessID),
			Parent: int(entry.ParentProcessID),
			Name:   syscall.UTF16ToString(entry.ExeFile[:]),
		})
	}
	// Only the end of the list says that every process was read; any other
	// error leaves a part of one, which answers for nothing.
	return runner.Snapshot{Processes: found, Whole: errors.Is(err, syscall.ERROR_NO_MORE_FILES)}
}
