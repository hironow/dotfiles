package machine_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

func TestOnlyAToolThatWorkedSaysSomething(t *testing.T) {
	t.Parallel()
	cases := []struct {
		answer machine.Answer
		worked bool
		said   string
	}{
		{machine.Answer{Found: true, Stdout: "a \r\nb\r\n"}, true, "a"},
		{machine.Answer{Found: true, Stdout: "a", ExitCode: 1}, false, ""},
		{machine.Answer{Stdout: "a"}, false, ""},
		{machine.Answer{Found: true, Stderr: "noise"}, true, ""},
	}
	for _, c := range cases {
		if c.answer.Worked() != c.worked || c.answer.Said() != c.said {
			t.Errorf("%+v: Worked() = %v, Said() = %q; want %v, %q", c.answer, c.answer.Worked(), c.answer.Said(), c.worked, c.said)
		}
	}
}

func TestAFailureNamesTheErrorBeforeTheOutput(t *testing.T) {
	t.Parallel()
	for want, answer := range map[string]machine.Answer{
		"exit 3: locked":    {Found: true, ExitCode: 3, Stdout: "listing", Stderr: "locked\nmore"},
		"exit 1: listing":   {Found: true, ExitCode: 1, Stdout: "listing"},
		"exit 127: missing": {ExitCode: 127, Stderr: "missing"},
	} {
		if got := answer.Failure(); got != want {
			t.Errorf("Failure() = %q, want %q", got, want)
		}
	}
}

func TestAVersionIsTheFirstLineOfEitherStream(t *testing.T) {
	t.Parallel()
	cases := []struct {
		answer machine.Answer
		want   machine.Tool
	}{
		{machine.Answer{Found: true, Stdout: "git version 2\r\nmore"}, machine.Tool{Found: true, Version: "git version 2"}},
		{machine.Answer{Found: true, Stderr: "java 21"}, machine.Tool{Found: true, Version: "java 21"}},
		{machine.Answer{Found: true, Stdout: "a", Stderr: "b"}, machine.Tool{Found: true, Version: "a"}},
		{machine.Answer{Stderr: "not found"}, machine.Tool{}},
		{machine.Answer{Found: true, ExitCode: 72, Stdout: "a", Stderr: "b"}, machine.Tool{Found: true, Failure: "exit 72: b"}},
	}
	for _, c := range cases {
		if got := c.answer.Tool(); got != c.want {
			t.Errorf("%+v: Tool() = %+v, want %+v", c.answer, got, c.want)
		}
	}
	if got := (machine.Answer{Stdout: "a", Stderr: "b"}).Combined(); got != "a\nb" {
		t.Errorf("Combined() = %q, want both streams", got)
	}
}

func TestTheHostIsReadFromTheSystemAndItsKernel(t *testing.T) {
	t.Parallel()
	cases := []struct {
		system, kernel string
		want           machine.Host
	}{
		{"windows", "", windows},
		{"darwin", "", mac},
		{"linux", "6.8.0-generic\n", linux},
		{"linux", "5.15.167.4-Microsoft-standard-WSL2\n", wsl},
		{"linux", "", linux},
	}
	for _, c := range cases {
		if got := machine.HostOf(c.system, c.kernel); got != c.want {
			t.Errorf("HostOf(%q, %q) = %+v, want %+v", c.system, c.kernel, got, c.want)
		}
	}
}

func said(text string) machine.Answer { return machine.Answer{Found: true, Stdout: text} }

func failed(text string) machine.Answer {
	return machine.Answer{Found: true, ExitCode: 1, Stdout: text}
}

func TestPodmanIsReadWithoutAGuess(t *testing.T) {
	t.Parallel()
	full := machine.PodmanFrom(said("podman version 5.7.1\n"), said("5.7.1\n"), said("one\ntwo\n"))
	if !full.Installed || full.CLIVersion != "podman version 5.7.1" || full.EngineVersion != "5.7.1" ||
		!full.MachinesListed || len(full.Machines) != 2 {
		t.Errorf("facts = %+v, want everything that was said", full)
	}
	broken := machine.PodmanFrom(failed("x"), failed("4.0.0"), failed("one"))
	if !broken.Installed || broken.CLIVersion != "" || broken.EngineVersion != "" || broken.MachinesListed || broken.Machines != nil {
		t.Errorf("facts = %+v, want nothing from answers that failed", broken)
	}
	if none := machine.PodmanFrom(machine.Answer{}, machine.Answer{}, machine.Answer{}); none.Installed {
		t.Errorf("facts = %+v, want no podman", none)
	}
}

func TestOnlyALineOfPodmanItselfIsAVersion(t *testing.T) {
	t.Parallel()
	for _, line := range []string{
		"podman version", "docker version 5.7.1", "podman release 5.7.1", "podman version 6", "podman version v6.1",
	} {
		facts := machine.PodmanFacts{Installed: true, CLIVersion: line, EngineVersion: "6.1.0"}
		if got := only(t, machine.Podman(linux, facts)); got.Level != report.Err || !strings.Contains(got.Detail, "unrecognized") {
			t.Errorf("CLI %q = %+v, want an unrecognized version", line, got)
		}
	}
	for _, version := range []string{"6", "v6.1"} {
		facts := machine.PodmanFacts{Installed: true, CLIVersion: "podman version 6.1.0", EngineVersion: version}
		if got := only(t, machine.Podman(linux, facts)); got.Level != report.Err || !strings.Contains(got.Detail, "unreadable") {
			t.Errorf("engine %q = %+v, want an unreadable version", version, got)
		}
	}
}

func TestAPackageListCountsOnlyWhenBothHalvesWereRead(t *testing.T) {
	t.Parallel()
	both := machine.PackagesFrom(said("a\nb\n"), said("c\n"))
	if !both.Readable || len(both.Formulae) != 2 || len(both.Casks) != 1 {
		t.Errorf("packages = %+v", both)
	}
	for _, half := range []machine.BrewPackages{
		machine.PackagesFrom(failed("a"), said("c")), machine.PackagesFrom(said("a"), failed("c")),
	} {
		if half.Readable || half.Formulae != nil || half.Casks != nil {
			t.Errorf("packages = %+v, want none", half)
		}
	}
}

func TestTheOuterJustsOwnErrorSaysNothingAboutPath(t *testing.T) {
	t.Parallel()
	run := machine.ValidationFrom(machine.Answer{
		Found: true, ExitCode: 2, Stdout: "/a/foo\r\nerror: recipe is a word\r\n",
		Stderr: "error: recipe `validate-path-duplicates` failed with exit code 2",
	})
	if run.ExitCode != 2 || run.Output != "/a/foo\nerror: recipe is a word\n" {
		t.Errorf("validation = %+v, want the recipe's own lines", run)
	}
}

func TestTheWindowsSdkIsNamedByItsWholePath(t *testing.T) {
	t.Parallel()
	if got := machine.WindowsSDK([]string{"c/one", "d/two"}); got != "/mnt/c/one" {
		t.Errorf("WindowsSDK = %q, want the first one below /mnt", got)
	}
	if got := machine.WindowsSDK(nil); got != "" {
		t.Errorf("WindowsSDK = %q, want none", got)
	}
}

// wide writes text the way wsl.exe does: UTF-16LE.
func wide(text string) string {
	var out []byte
	for _, b := range []byte(text) {
		out = append(out, b, 0)
	}
	return string(out)
}

func TestTheRunningDistrosAreReadFromWhatWslWrites(t *testing.T) {
	t.Parallel()
	list := said(wide("Ubuntu-26.04\r\nMy Distro\r\n\r\n"))
	names := machine.RunningDistros(list)
	if len(names) != 2 || names[0] != "Ubuntu-26.04" || names[1] != "My Distro" {
		t.Fatalf("RunningDistros = %q", names)
	}
	root := machine.RootOf("My Distro", said(wide("ext4 rw,relatime\r\n")))
	if root != (machine.DistroRoot{Distro: "My Distro", Mount: "ext4 rw,relatime"}) {
		t.Errorf("RootOf = %+v", root)
	}
	if probe := machine.WslProbeFrom(list, []machine.DistroRoot{root}); !probe.Listed || len(probe.Roots) != 1 {
		t.Errorf("probe = %+v", probe)
	}
	// A list that failed names no distro; a machine without WSL has none.
	broken := failed(wide("Ubuntu\r\n"))
	if names := machine.RunningDistros(broken); names != nil || machine.WslProbeFrom(broken, nil).Listed {
		t.Errorf("a list that failed = %q, want none", names)
	}
	if !machine.WslProbeFrom(machine.Answer{}, nil).Listed {
		t.Error("a machine without wsl.exe has nothing to list, and that is no failure")
	}
}
