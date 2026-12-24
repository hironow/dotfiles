package runner

import (
	"slices"
	"testing"
	"time"
)

func TestEachSystemKeepsItsRunnerSomewhereElse(t *testing.T) {
	windows := InstallsAt("windows", "C:/Users/ci")
	want := []string{"C:/Users/ci/actions-runner-win", "C:/Users/ci/actions-runner", "C:/actions-runner"}
	if !slices.Equal(windows, want) {
		t.Errorf("windows: %q", windows)
	}
	if linux := InstallsAt("linux", "/home/ci"); !slices.Equal(linux, []string{
		"/home/*/actions-runner*", "/root/actions-runner*", "/opt/actions-runner*",
	}) {
		t.Errorf("linux: %q", linux)
	}
	if got, want := InstallMark("windows"), "config.cmd"; got != want {
		t.Errorf("windows: %q", got)
	}
	if !HasDistro("windows") {
		t.Error("windows: no distro")
	}
	for _, goos := range []string{"linux", "darwin"} {
		if got, want := InstallMark(goos), "config.sh"; got != want {
			t.Errorf("%s: %q", goos, got)
		}
		if got, want := DiskPath(goos, "/home/ci"), "/"; got != want {
			t.Errorf("%s: %q", goos, got)
		}
		if HasDistro(goos) {
			t.Errorf("%s: a distro", goos)
		}
	}
	if got, want := DiskPath("windows", "C:/Users/ci"), "C:/Users/ci"; got != want {
		t.Errorf("windows: %q", got)
	}
}

// Only Windows has these two stages: its runner writes the temporary files of
// a job below the install, and bun cannot overwrite a program that a process
// of the user holds open.
func TestTheStagesOfWindowsBelongToWindowsAlone(t *testing.T) {
	if got, want := Scratch("windows"), "_temp"; got != want {
		t.Errorf("windows: %q", got)
	}
	if got, want := BunLitter("windows", "C:/Users/ci"), "C:/Users/ci/.bun/bin"; got != want {
		t.Errorf("windows: %q", got)
	}
	for _, goos := range []string{"linux", "darwin"} {
		if got := Scratch(goos); got != "" {
			t.Errorf("%s: %q", goos, got)
		}
		if got := BunLitter(goos, "/home/ci"); got != "" {
			t.Errorf("%s: %q", goos, got)
		}
	}
}

func TestAProgramThatBunRenamedAsideGoesAfterADay(t *testing.T) {
	old, fresh := now.Add(-24*time.Hour-time.Second), now.Add(-24*time.Hour)
	entries := []Entry{
		{Name: "bun.exe.stale-1a2b", Kind: File, Changed: old},
		{Name: "bunx.exe.stale-1a2b", Kind: File, Changed: fresh},
		{Name: "bun.exe", Kind: File, Changed: old},
		{Name: "linked.stale-9", Kind: Link, Changed: old},
		{Name: "folder.stale-9", Kind: Folder, Changed: old},
	}
	if got := StaleBun(entries, now); !slices.Equal(got, []string{"bun.exe.stale-1a2b"}) {
		t.Errorf("%q", got)
	}
}

func TestWhatACancelledJobLeftGoesAfterItsAge(t *testing.T) {
	age := 7 * 24 * time.Hour
	entries := []Entry{
		{Name: "old", Kind: Folder, Changed: now.Add(-age - time.Second)},
		{Name: "kept", Kind: Folder, Changed: now.Add(-age)},
		{Name: "old.sh", Kind: File, Changed: now.Add(-age - time.Second)},
		{Name: "linked", Kind: Link, Changed: now.Add(-900 * time.Hour)},
	}
	if got := OldFolders(entries, now, age); !slices.Equal(got, []string{"old"}) {
		t.Errorf("%q", got)
	}
	if got := OldLogs(entries, now, age); !slices.Equal(got, []string{"old.sh"}) {
		t.Errorf("%q", got)
	}
}
