package system_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

var _ port.Terminal = system.Terminal{}

// TestMain lets this test binary stand in for a tool: with SYSTEM_TEST_EXIT it
// ends at once with that exit code, and with the variable of asProgram it is
// one of the programs below. A child gets one of the two, always: without
// them it would run these tests again.
func TestMain(m *testing.M) {
	var code int
	if _, err := fmt.Sscan(os.Getenv("SYSTEM_TEST_EXIT"), &code); err == nil {
		os.Exit(code)
	}
	if name := os.Getenv(asProgram); name != "" {
		program(name)
	}
	os.Exit(m.Run())
}

func TestAttachReturnsTheExitCodeOfTheTool(t *testing.T) {
	self, err := os.Executable()
	must(t, err)
	for _, code := range []int{0, 1, 3} {
		env := append(os.Environ(), fmt.Sprintf("SYSTEM_TEST_EXIT=%d", code))
		if got, err := (system.Terminal{}).Attach(context.Background(), env, self); got != code || err != nil {
			t.Errorf("exit %d came back as %d (%v)", code, got, err)
		}
	}
	if _, err := (system.Terminal{}).Attach(context.Background(), nil, self+"-gone"); err == nil {
		t.Error("a tool that is not there started")
	}
}
