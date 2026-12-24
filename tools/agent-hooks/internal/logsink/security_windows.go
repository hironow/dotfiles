//go:build windows

package logsink

import (
	"errors"
	"fmt"
	"os"
)

// Owner is who a log file and its directories must belong to: a SID in its
// string form, which is what the security descriptor of a file carries.
type Owner = string

// CurrentOwner reports that the file log is not on Windows yet.
func CurrentOwner() (Owner, error) { return "", windowsFileLogError() }

// openFlags adds nothing: Windows has no O_NONBLOCK.
func openFlags(flags int) int { return flags }

// checkDirectoryOwner reports that the file log is not on Windows yet.
func checkDirectoryOwner(_ *os.File, _ os.FileInfo, _ string, _ Owner) error {
	return windowsFileLogError()
}

// checkFileOwner reports that the file log is not on Windows yet.
func checkFileOwner(_ *os.File, _ os.FileInfo, _ string, _ Owner) error {
	return windowsFileLogError()
}

// checkFileLinks reports that the file log is not on Windows yet.
func checkFileLinks(_ *os.File, _ os.FileInfo, _ string) error {
	return windowsFileLogError()
}

// lockSalt reports that the file log is not on Windows yet.
func lockSalt(_ *os.File) error { return windowsFileLogError() }

func windowsFileLogError() error {
	return fmt.Errorf("file log is not on Windows yet: %w", errors.ErrUnsupported)
}
