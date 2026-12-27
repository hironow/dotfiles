package system_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

var _ port.AgentCli = system.AgentCli{}

// asProgram names the program that this test binary is for a test.
const asProgram = "SYSTEM_TEST_PROGRAM"

func program(name string) {
	switch name {
	case "tell":
		folder, _ := os.Getwd()
		input, _ := io.ReadAll(os.Stdin)
		fmt.Printf("%s|%d|%s|%s|%s", filepath.Base(folder), len(input), os.Getenv("ONLY_THIS_RUN"), os.Getenv("FROM_THE_PARENT"), os.Args[1])
		fmt.Fprint(os.Stderr, "a note")
		os.Exit(3)
	case "answer":
		folder, _ := os.Getwd()
		input, _ := io.ReadAll(os.Stdin)
		fmt.Printf("%s|%s|%s|%s", filepath.Base(folder), filepath.Base(os.Getenv("XDG_STATE_HOME")), input, os.Args[1])
		fmt.Fprint(os.Stderr, "a note")
		os.Exit(2)
	case "hang":
		time.Sleep(time.Minute)
		os.Exit(0)
	case "leave":
		// What stays behind holds the output longer than anyone waits.
		self, _ := os.Executable()
		left := exec.Command(self) //nolint:gosec,noctx // G204: this test binary, which ends by itself.
		left.Env, left.Stdout = append(os.Environ(), asProgram+"=hang"), os.Stdout
		if left.Start() != nil {
			os.Exit(98)
		}
		fmt.Print(left.Process.Pid)
		os.Exit(0)
	}
	os.Exit(99)
}

func TestAnAgentsToolGetsItsOwnFolderAndEnvironmentAndNoInput(t *testing.T) {
	t.Setenv("FROM_THE_PARENT", "leaked")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	folder := filepath.Join(t.TempDir(), "home")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := system.AgentCli{}.RunIn(t.Context(), folder, []string{asProgram + "=tell", "ONLY_THIS_RUN=yes"}, self, "word")
	if want := (port.Output{Stdout: "home|0|yes||word", Stderr: "a note", ExitCode: 3}); err != nil || out != want {
		t.Errorf("RunIn() = %+v, %v; want %+v", out, err, want)
	}
}

func TestAnAgentsToolThatHangsIsStopped(t *testing.T) {
	t.Parallel()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if out, err := (system.AgentCli{}).RunIn(ctx, t.TempDir(), []string{asProgram + "=hang"}, self); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("RunIn() = %+v, %v; want no answer in time", out, err)
	}
	if _, err := (system.AgentCli{}).RunIn(ctx, t.TempDir(), []string{asProgram + "=hang"}, self); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("a run without time left = %v", err)
	}
}

func TestAnAgentsToolThatIsNotThereIsNoAnswer(t *testing.T) {
	t.Parallel()
	if out, err := (system.AgentCli{}).RunIn(t.Context(), t.TempDir(), nil, filepath.Join(t.TempDir(), "gone")); err == nil {
		t.Errorf("RunIn() = %+v", out)
	}
}

func TestAToolThatHangsIsNoAnswer(t *testing.T) {
	t.Setenv(asProgram, "hang")
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 200*time.Millisecond)
	defer cancel()
	if out, err := (system.Commands{}).Run(ctx, self); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Run() = %+v, %v; want no answer in time", out, err)
	}
}

func TestAToolThatLeavesAProgramRunningHasAnswered(t *testing.T) {
	t.Parallel()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	out, err := system.AgentCli{}.RunIn(t.Context(), "", append(os.Environ(), asProgram+"=leave"), self)
	left, errPid := strconv.Atoi(out.Stdout)
	if err != nil || errPid != nil || out.ExitCode != 0 || out.Stderr != "" {
		t.Fatalf("RunIn() = %+v, %v; want the answer and no error", out, err)
	}
	program, err := os.FindProcess(left)
	if err != nil {
		t.Fatal(err)
	}
	if err := program.Kill(); err != nil {
		t.Error(err)
	}
	_, _ = program.Wait() // Unix knows only its own children
}
