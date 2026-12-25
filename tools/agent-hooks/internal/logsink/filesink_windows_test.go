//go:build windows

package logsink_test

import (
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/logsink"
)

var _ logsink.Sink = (*logsink.FileSink)(nil)

func openWindowsSink(t *testing.T, base string) *logsink.FileSink {
	t.Helper()
	owner, err := logsink.CurrentOwner()
	if err != nil {
		t.Fatal(err)
	}
	sink, err := logsink.OpenFileSink(base, owner)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := sink.Close(); err != nil {
			t.Error(err)
		}
	})
	return sink
}

// TestWindowsFileLogWritesAndReads is B4: the file log works on Windows,
// through the same body as POSIX.
func TestWindowsFileLogWritesAndReads(t *testing.T) {
	sink := openWindowsSink(t, t.TempDir())
	now := time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	for _, line := range []string{"{\"a\":1}\n", "{\"a\":2}\n"} {
		if err := sink.Write(now, []byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := sink.Read(now, 1)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "{\"a\":1}\n{\"a\":2}\n" {
		t.Fatalf("Read = %q", got)
	}
}

// TestWindowsFileLogSaltIsMadeOnceAndKept covers the salt's lock and its
// atomic creation on Windows: a second sink over the same base reads the
// same bytes.
func TestWindowsFileLogSaltIsMadeOnceAndKept(t *testing.T) {
	base := t.TempDir()
	first, ok := openWindowsSink(t, base).Salt()
	if !ok || len(first) != logsink.SaltSize {
		t.Fatalf("Salt = %x, %v", first, ok)
	}
	second, ok := openWindowsSink(t, base).Salt()
	if !ok || string(second) != string(first) {
		t.Fatalf("the second salt is %x, want %x", second, first)
	}
}

// TestWindowsFileLogRefusesAnotherOwner: a directory owned by somebody
// else is not this user's log. SYSTEM stands in for that somebody.
func TestWindowsFileLogRefusesAnotherOwner(t *testing.T) {
	sink, err := logsink.OpenFileSink(t.TempDir(), "S-1-5-18")
	if sink != nil || err == nil || !strings.Contains(err.Error(), "not this user") {
		t.Fatalf("OpenFileSink = %v, %v", sink, err)
	}
}
