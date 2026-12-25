//go:build !unix && !windows

package main

import (
	"errors"
	"fmt"
	"io"
)

// releasesLock has no implementation here: agent-hook ships only to Unix and
// Windows, and build refuses every other system.
type releasesLock struct{}

func lockReleases(string, io.Writer) (releasesLock, error) {
	return releasesLock{}, fmt.Errorf("locking a releases directory: %w", errors.ErrUnsupported)
}

func (releasesLock) release() {}
