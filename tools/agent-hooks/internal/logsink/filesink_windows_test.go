//go:build windows

package logsink_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/logsink"
)

var _ logsink.Sink = (*logsink.FileSink)(nil)

func TestWindowsFileLogIsUnsupported(t *testing.T) {
	if owner, err := logsink.CurrentOwner(); owner != "" || !errors.Is(err, errors.ErrUnsupported) {
		t.Fatalf("CurrentOwner = %q, %v", owner, err)
	}
	sink, err := logsink.OpenFileSink(t.TempDir(), "")
	if sink != nil || !errors.Is(err, errors.ErrUnsupported) || !strings.Contains(err.Error(), "not on Windows yet") {
		t.Fatalf("OpenFileSink = %v, %v", sink, err)
	}
}
