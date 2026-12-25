//go:build windows

package launch

import (
	"errors"
	"fmt"
	"os"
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
)

// errJobClosed is the answer to a child that comes after the job has ended.
var errJobClosed = errors.New("the job has ended already")

var (
	kernel32                    = syscall.NewLazyDLL("kernel32.dll")
	procCreateJobObject         = kernel32.NewProc("CreateJobObjectW")
	procSetInformationJobObject = kernel32.NewProc("SetInformationJobObject")
	procAssignProcessToJob      = kernel32.NewProc("AssignProcessToJobObject")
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

// jobObject holds the one handle whose closing ends the job. The lock keeps
// a deadline from closing it under an assign: Windows gives the number of a
// closed handle to the next thing it opens.
type jobObject struct {
	mu     sync.Mutex
	handle syscall.Handle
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

// assign puts a started child into the job. It uses the handle os/exec
// holds, so it can never reach another process that got the same PID.
//
// A command that finishes between Start and here cannot be assigned any
// more, and needs no job: that case is not an error. Anything the child
// started before it was assigned stays outside the job, a window of a few
// microseconds that os/exec leaves no way to close (a suspended start would
// need the main thread's handle, which it does not give out).
func (j *jobObject) assign(child *os.Process) error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handle == 0 {
		return errJobClosed
	}
	var refused error
	err := child.WithHandle(func(handle uintptr) {
		ok, _, callErr := procAssignProcessToJob.Call(uintptr(j.handle), handle)
		if ok == 0 && !hasExited(syscall.Handle(handle)) {
			refused = callErr
		}
	})
	if err := errors.Join(err, refused); err != nil {
		return fmt.Errorf("assign child %d to the job: %w", child.Pid, err)
	}
	return nil
}

// hasExited reports whether the process has ended: Windows signals its
// handle then.
func hasExited(process syscall.Handle) bool {
	event, err := syscall.WaitForSingleObject(process, 0)
	return err == nil && event == syscall.WAIT_OBJECT_0
}

// close ends the job and everything still in it. The deadline and the end
// of Run both call it, and the second call has nothing left to do.
func (j *jobObject) close() error {
	j.mu.Lock()
	defer j.mu.Unlock()
	if j.handle == 0 {
		return nil
	}
	handle := j.handle
	j.handle = 0
	if err := syscall.CloseHandle(handle); err != nil {
		return fmt.Errorf("close the job: %w", err)
	}
	return nil
}
