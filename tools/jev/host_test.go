package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// asProgram names the part this test binary plays when a test starts it as a
// program of its own.
const asProgram = "JEV_TEST_AS_PROGRAM"

// TestMain lets this binary stand in for the programs the host runs, so that
// real processes are started without needing any other program.
func TestMain(m *testing.M) {
	switch os.Getenv(asProgram) {
	case "print-arguments":
		// Each argument is quoted by Go, so one line is one argument.
		for _, arg := range os.Args[1:] {
			fmt.Printf("%q\n", arg)
		}
		os.Exit(0)
	case "leave-a-child":
		// The child keeps this program's standard output open.
		leaveSleeper()
		os.Exit(3)
	case "wait-with-a-child":
		leaveSleeper()
		time.Sleep(time.Minute)
	case "sleep":
		time.Sleep(time.Minute)
	case "fail":
		fmt.Fprintln(os.Stderr, "usage limit reached")
		os.Exit(7)
	}
	os.Exit(m.Run())
}

// leaveSleeper starts one child that holds this program's output open. Its
// environment holds nothing but its part: with a second entry of that name, the
// child would read the first one, play its parent, and start the next child,
// and so on without end.
func leaveSleeper() {
	child := exec.Command(thisProgram())
	child.Env = []string{asProgram + "=sleep"}
	child.Stdout, child.Stderr = os.Stdout, os.Stderr
	if err := child.Start(); err != nil {
		panic(err)
	}
	fmt.Println(child.Process.Pid)
}

func thisProgram() string {
	path, err := os.Executable()
	if err != nil {
		panic(err)
	}
	return path
}

// playing is this process's environment with a part to play in it.
func playing(part string) map[string]string {
	env := environMap(os.Environ())
	env[asProgram] = part
	return env
}

func TestAProgramThatFailsKeepsItsCodeAndItsReason(t *testing.T) {
	result, err := host{}.Run([]string{thisProgram()}, playing("fail"), "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if result.Code != 7 || !strings.Contains(result.Stderr, "usage limit reached") {
		t.Fatalf("result = %+v, want exit code 7 and the reason", result)
	}
}

// A program that has ended is done, even when something it started still holds
// its output open.
func TestAChildThatHoldsTheOutputDoesNotHoldTheLaunch(t *testing.T) {
	begin := time.Now()
	result, err := host{}.Run([]string{thisProgram()}, playing("leave-a-child"), "", time.Minute)
	t.Cleanup(func() { endChild(t, result.Stdout) })
	if err != nil {
		t.Fatal(err)
	}
	if result.Code != 3 {
		t.Fatalf("result = %+v, want exit code 3", result)
	}
	if took := time.Since(begin); took > 20*time.Second {
		t.Fatalf("it took %v", took)
	}
}

func TestATimeoutHoldsWhenAChildKeepsTheOutput(t *testing.T) {
	begin := time.Now()
	result, err := host{}.Run([]string{thisProgram()}, playing("wait-with-a-child"), "", 2*time.Second)
	t.Cleanup(func() { endChild(t, result.Stdout) })
	if err == nil || !strings.Contains(err.Error(), "2s") {
		t.Fatalf("err = %v, want one that says what the limit was", err)
	}
	if took := time.Since(begin); took > 20*time.Second {
		t.Fatalf("it took %v, although the limit was two seconds", took)
	}
}

// endChild ends the child a helper left behind: the helper printed its process
// id, and nothing else can have it while the child still runs.
func endChild(t *testing.T, printed string) {
	t.Helper()
	var pid int
	if _, err := fmt.Sscan(printed, &pid); err != nil {
		t.Logf("no child to end: %q", printed)
		return
	}
	child, err := os.FindProcess(pid)
	if err != nil {
		return
	}
	_ = child.Kill()
}

func TestAProgramThatIsNotThereIsAnError(t *testing.T) {
	if _, err := (host{}).Run([]string{filepath.Join(t.TempDir(), "nothing")}, playing(""), "", 0); err == nil {
		t.Fatal("a program that is not there was run")
	}
}
