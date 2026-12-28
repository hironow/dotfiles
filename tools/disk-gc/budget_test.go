package main

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/fake"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
)

const outOfTime = "out of time: "

// The hook at the end of a job starts one deletion after the other until its
// time is over. What has started then is finished, and the rest stays whole.
func TestTheHookStartsNoFolderAfterItsTime(t *testing.T) {
	// The job check that comes right after the start of each folder.
	startOf := map[string]int{"bin.2.1": 2, "externals.2.1": 4, "_work/_tool/go/1.25.0": 6, "_work/_update": 8, "_work/cold": 10}
	const last = 11
	for over := 1; over <= last; over++ {
		t.Run(strconv.Itoa(over), func(t *testing.T) {
			h := newHost(t)
			h.fakes.Jobs = func(check int) fake.Answer {
				if check == over {
					h.elapsed = time.Minute
				}
				return fake.Answer{Out: noJob}
			}
			out, code := h.run(t, "--job-end")
			for name, start := range startOf {
				if gone := !exists(h.at(name)); gone != (start <= over) {
					t.Errorf("%s is gone: %v", name, gone)
				}
			}
			want := 1
			if over >= startOf["_work/cold"] {
				want = 0 // nothing was left to start
			}
			if said := strings.Count(out, outOfTime); code != 0 || said != want {
				t.Errorf("exit %d, said %d times that the time is over, want %d\n%s", code, said, want, out)
			}
			h.wantNoTrash(t)
		})
	}
}

func TestTheHookStartsNoImageAfterItsTime(t *testing.T) {
	for name, c := range map[string]struct {
		before string // the command of Podman that takes most of the time
		times  int    // and the how manieth of them
		want   string
	}{
		"a removal is finished":           {"rmi ", 1, "image b, image c"},
		"the list of the containers":      {"ps ", 1, "container z, image a, image b, image c"},
		"the last look at the image":      {"image inspect ", 2, "image a, image b, image c"},
		"the first look at another image": {"image inspect ", 3, "image b, image c"},
	} {
		t.Run(name, func(t *testing.T) {
			h := engineHost(t, []fake.Container{container("z", "z", "exited", aged)}, []fake.Image{image("a", aged), image("b", aged), image("c", aged)})
			seen := 0
			h.fakes.Podman.Before = func(command string) {
				if strings.HasPrefix(command, c.before) {
					if seen++; seen == c.times {
						h.elapsed = time.Minute
					}
				}
			}
			out, code := h.run(t, "--job-end")
			if code != 0 || h.left() != c.want || strings.Count(out, outOfTime) != 1 {
				t.Errorf("exit %d, left %s\n%s", code, h.left(), out)
			}
		})
	}
}

// To look at an image takes Podman seconds on a slow disk.
func TestTheHookLooksAtNoImageAfterItsTime(t *testing.T) {
	h := engineHost(t, nil, []fake.Image{image("a", aged), image("b", aged)})
	h.fakes.Podman.Before = func(command string) {
		if strings.HasPrefix(command, "rmi ") {
			h.elapsed = time.Minute
		}
	}
	h.run(t, "--job-end")
	if last := h.fakes.Ran[len(h.fakes.Ran)-1]; last != "podman rmi --no-prune "+fake.ID("a") {
		t.Errorf("the last command is %q", last)
	}
}

// Each question can take Podman minutes, and there is one for each container. So
// the command that is running when the time ends is the last one. Only a removal
// goes on: an image that has lost a name goes as well.
func TestTheHookAsksPodmanNothingAfterItsTime(t *testing.T) {
	sweep := func(t *testing.T, over int) (ran []string, out string) {
		t.Helper()
		h := engineHost(t,
			[]fake.Container{container("x", "x", "exited", aged), container("y", "c", "running", aged), container("z", "z", "exited", aged)},
			[]fake.Image{image("a", aged, "one:latest", "two:latest"), image("b", aged), image("c", aged)})
		commands := 0
		h.fakes.Podman.Before = func(string) {
			if commands++; commands == over {
				h.elapsed = time.Minute
			}
		}
		out, code := h.run(t, "--job-end")
		if code != 0 {
			t.Errorf("exit %d\n%s", code, out)
		}
		return h.fakes.Ran, out
	}
	all, _ := sweep(t, 0)
	for over := 1; over <= len(all); over++ {
		t.Run(strconv.Itoa(over), func(t *testing.T) {
			last := over
			for strings.HasPrefix(all[last-1], "podman untag ") {
				last++
			}
			ran, out := sweep(t, over)
			if !slices.Equal(ran, all[:last]) {
				t.Errorf("the time ended during %q; ran after it: %q\n%s", all[over-1], ran[over:], out)
			}
		})
	}
}

// slow lets the time of a sweep pass as soon as it knows that no job runs.
func (h *host) slow() {
	h.fakes.Jobs = func(int) fake.Answer {
		h.elapsed = time.Hour
		return fake.Answer{Out: noJob}
	}
}

func TestNoStageOfTheHookStartsAfterItsTime(t *testing.T) {
	h := newHost(t)
	h.windows(t)
	h.user = 0
	h.lookUp = func(int) (name, home string, err error) { return "ci", "/home/ci", nil }
	h.fakes.Podman = &fake.Podman{Containers: []fake.Container{container("a", "a", "exited", aged)}, Images: []fake.Image{image("b", aged)}}
	h.env["RUNNER_GC_ROOT"], h.env["RUNNER_GC_ALLOW_BUSY"] = h.install, "1"
	for _, line := range []string{"apt-get", "journalctl", "fstrim"} {
		h.fakes.Answers[line] = fake.Answer{}
	}
	trash, bun := h.at(cleanup.Trash+"/0/left/x"), filepath.Join(h.home, ".bun", "bin", "bun.exe.stale-old")
	put(t, trash)
	h.slow()

	out, code := h.run(t, "--job-end")
	if code != 0 || strings.Count(out, outOfTime) != 1 || !strings.Contains(out, "done — ") {
		t.Errorf("exit %d\n%s", code, out)
	}
	h.wantAll(t, out)
	if h.left() != "container a, image b" || !exists(trash) || !exists(bun) {
		t.Errorf("left %s, the trash is there: %v, the litter of bun is there: %v\n%s", h.left(), exists(trash), exists(bun), out)
	}
	for _, line := range h.fakes.Ran {
		if !strings.HasPrefix(line, "podman ") {
			t.Errorf("ran %q", line)
		}
	}
}

// The timer, and a person, wait for the end: at some time the disk has to be
// freed.
func TestEveryOtherSweepTakesTheTimeItNeeds(t *testing.T) {
	h := newHost(t)
	h.slow()
	out, code := h.run(t)
	if left := h.there(); code != 0 || len(left) != 0 || strings.Contains(out, outOfTime) {
		t.Errorf("exit %d, still there %q\n%s", code, left, out)
	}
}

func TestADryRunOfTheHookSaysEverythingHoweverLongItTakes(t *testing.T) {
	h := newHost(t)
	h.env["RUNNER_GC_DRY_RUN"] = "1"
	h.slow()
	out, code := h.run(t, "--job-end")
	for _, want := range []string{"_diag: would remove 2 file(s)", "runner: would remove externals.2.1 (", "workspaces: would remove cold ("} {
		if !strings.Contains(out, "DRY-RUN: "+want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if code != 0 || strings.Contains(out, outOfTime) {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestTheNextSweepGoesOnWhereTheHookStopped(t *testing.T) {
	h := newHost(t)
	h.slow()
	out, _ := h.run(t, "--job-end")
	h.wantAll(t, out)
	h.elapsed, h.fakes.Jobs = 0, jobs(noJob)
	if out, code := h.run(t, "--job-end"); code != 0 || len(h.there()) != 0 {
		t.Errorf("exit %d, still there %q\n%s", code, h.there(), out)
	}
}
