package system_test

import (
	"runtime"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

var _ port.PersistedEnv = system.PersistedEnv{}

func TestWindowsKeepsAnEnvironmentOutsideOfEveryProcess(t *testing.T) {
	t.Parallel()
	registry := system.PersistedEnv{}
	const name = "DOTFILES_DOCTOR_TEST_IS_NEVER_SET"
	for _, scope := range []port.Scope{port.User, port.Machine} {
		if value, set, err := registry.Get(scope, name); err != nil || set || value != "" {
			t.Errorf("%s of the %s = %q, %v, %v; want none", name, scope, value, set, err)
		}
	}
	// Every Windows has this one, and no other OS has a registry.
	want := ""
	if runtime.GOOS == "windows" {
		want = "Windows_NT"
	}
	if value, set, err := registry.Get(port.Machine, "OS"); err != nil || set != (want != "") || value != want {
		t.Errorf("OS = %q, %v, %v; want %q", value, set, err, want)
	}
}
