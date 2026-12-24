//go:build windows

package launch

import (
	"errors"
	"fmt"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// A job object is Windows' process group: a child assigned to one carries
// every process it starts into the same job, and closing the last handle to
// a job with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE ends all of them. That is
// what the POSIX side gets from a process group and SIGKILL.
const (
	jobObjectExtendedLimitInformation = 9
	jobObjectLimitKillOnJobClose      = 0x2000
	processTerminate                  = 0x0001
	processSetQuota                   = 0x0100
	processQueryLimitedInformation    = 0x1000
	stillActive                       = 259
)

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObject         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJob      = kernel32.NewProc("AssignProcessToJobObject")
	procOpenProcess             = kernel32.NewProc("OpenProcess")
	procGetExitCodeProcess      = kernel32.NewProc("GetExitCodeProcess")
)

type ioCounters struct {
	ReadOperationCount  uint64
	WriteOperationCount uint64
	OtherOperationCount uint64
	ReadTransferCount   uint64
	WriteTransferCount  uint64
	OtherTransferCount  uint64
}

type jobBasicLimitInformation struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinimumWorkingSetSize   uintptr
	MaximumWorkingSetSize   uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
}

type jobExtendedLimitInformation struct {
	BasicLimitInformation jobBasicLimitInformation
	IoInfo                ioCounters
	ProcessMemoryLimit    uintptr
	JobMemoryLimit        uintptr
	PeakProcessMemoryUsed uintptr
	PeakJobMemoryUsed     uintptr
}

// jobObject holds the one handle whose closing ends the job.
type jobObject struct {
	handle syscall.Handle
	once   sync.Once
	err    error
}

// newKillOnCloseJob makes an unnamed job that kills its members when this
// process closes it, including when this process dies without closing it.
func newKillOnCloseJob() (*jobObject, error) {
	handle, _, err := procCreateJobObject.Call(0, 0)
	if handle == 0 {
		return nil, fmt.Errorf("create job object: %w", err)
	}
	job := &jobObject{handle: syscall.Handle(handle)}
	limits := jobExtendedLimitInformation{}
	limits.BasicLimitInformation.LimitFlags = jobObjectLimitKillOnJobClose
	ok, _, err := procSetInformationJobObject.Call(
		handle,
		jobObjectExtendedLimitInformation,
		uintptr(unsafe.Pointer(&limits)),
		unsafe.Sizeof(limits),
	)
	runtime.KeepAlive(&limits)
	if ok == 0 {
		_ = job.close()
		return nil, fmt.Errorf("set the job's kill-on-close limit: %w", err)
	}
	return job, nil
}

// assign puts a started child into the job. The caller holds the child's
// own handle (os/exec keeps it until Wait), so the PID cannot be another
// process by the time this runs.
//
// A command that finishes between Start and here cannot be assigned any
// more, and needs no job: that case is not an error. Anything the child
// started before it was assigned stays outside the job, a window of a few
// microseconds that os/exec leaves no way to close (a suspended start would
// need the main thread's handle, which it does not give out).
func (j *jobObject) assign(pid int) error {
	handle, _, err := procOpenProcess.Call(processSetQuota|processTerminate, 0, uintptr(pid))
	if handle == 0 {
		return fmt.Errorf("open child %d: %w", pid, err)
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(handle)) }()
	ok, _, assignErr := procAssignProcessToJob.Call(uintptr(j.handle), handle)
	if ok != 0 {
		return nil
	}
	exited, exitedErr := hasExited(pid)
	if exitedErr == nil && exited {
		return nil
	}
	return fmt.Errorf("assign child %d to the job: %w", pid, assignErr)
}

// hasExited reports whether the process has already ended.
func hasExited(pid int) (bool, error) {
	handle, _, err := procOpenProcess.Call(processQueryLimitedInformation, 0, uintptr(pid))
	if handle == 0 {
		return false, fmt.Errorf("open child %d: %w", pid, err)
	}
	defer func() { _ = syscall.CloseHandle(syscall.Handle(handle)) }()
	var code uint32
	ok, _, codeErr := procGetExitCodeProcess.Call(handle, uintptr(unsafe.Pointer(&code)))
	runtime.KeepAlive(&code)
	if ok == 0 {
		return false, fmt.Errorf("read the exit code of %d: %w", pid, codeErr)
	}
	return code != stillActive, nil
}

// close ends the job and everything still in it. It is safe to call from
// several goroutines and more than once: the deadline's cancel function and
// the cleanup at the end of Run both call it.
func (j *jobObject) close() error {
	if j == nil {
		return nil
	}
	j.once.Do(func() {
		if j.handle == 0 {
			return
		}
		if err := syscall.CloseHandle(j.handle); err != nil && !errors.Is(err, syscall.EINVAL) {
			j.err = fmt.Errorf("close the job: %w", err)
		}
	})
	return j.err
}
