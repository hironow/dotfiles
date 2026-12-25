//go:build windows

package launch

import (
	"errors"
	"os"
	"testing"
)

// The deadline can close the job before the child is in it. The child is
// then refused by name, and nothing is done with the closed handle, whose
// number may already belong to something else.
func TestAClosedJobTakesNoChild(t *testing.T) {
	job, err := newKillOnCloseJob()
	if err != nil {
		t.Fatal(err)
	}
	if err := job.close(); err != nil {
		t.Fatal(err)
	}
	child, err := os.FindProcess(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = child.Release() }()
	if err := job.assign(child); !errors.Is(err, errJobClosed) {
		t.Errorf("assign to a closed job = %v, want errJobClosed", err)
	}
	if err := job.close(); err != nil {
		t.Errorf("the second close = %v, want nothing to do", err)
	}
}
