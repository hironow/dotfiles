//go:build !unix && !windows

package main

import (
	"errors"
	"fmt"
)

// switchLock has no implementation here: agent-hook ships only to Unix and
// Windows, and switch refuses every other system.
type switchLock struct{}

func takeSwitchLock(releaseDisk, string, []string) (switchLock, error) {
	return switchLock{}, fmt.Errorf("locking the switch: %w", errors.ErrUnsupported)
}

func (switchLock) release() {}
