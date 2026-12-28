package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/fake"
)

// The images and containers of these tests, by a letter each.
var (
	young = time.Now().Add(-time.Hour)
	aged  = time.Now().Add(-3 * time.Hour)
)

func engineHost(t *testing.T, containers []fake.Container, images []fake.Image) *host {
	t.Helper()
	h := newHost(t)
	h.env["RUNNER_GC_PODMAN_ONLY"] = "1"
	h.fakes.Podman = &fake.Podman{Containers: containers, Images: images}
	return h
}

func image(name string, created time.Time, tags ...string) fake.Image {
	return fake.Image{ID: fake.ID(name), Created: created, Tags: tags}
}

func container(name, image, status string, created time.Time) fake.Container {
	return fake.Container{ID: fake.ID(name), Image: fake.ID(image), Status: status, Created: created}
}

// left names what the engine still holds, by its letter.
func (h *host) left() string {
	var names []string
	for _, c := range h.fakes.Podman.Containers {
		names = append(names, "container "+name(c.ID))
	}
	for _, i := range h.fakes.Podman.Images {
		names = append(names, "image "+name(i.ID))
	}
	return strings.Join(names, ", ")
}

func name(id string) string {
	for letter := 'a'; letter <= 'z'; letter++ {
		if fake.ID(string(letter)) == id {
			return string(letter)
		}
	}
	return id
}

func TestOldContainersAndImagesGoAndTheOthersStay(t *testing.T) {
	h := engineHost(t,
		[]fake.Container{
			container("a", "a", "exited", aged), container("b", "b", "exited", young),
			container("c", "c", "running", aged), container("d", "d", "paused", aged),
		},
		[]fake.Image{
			image("a", aged, "app:1"), image("b", aged), image("c", aged), image("d", aged), image("e", young), image("f", aged),
			image("g", aged, "localhost/keep/model:latest"), image("h", aged, "one:latest", "two:latest"),
		})
	out, code := h.run(t)
	const want = "container b, container c, container d, image b, image c, image d, image e, image g"
	if got := h.left(); code != 0 || got != want {
		t.Errorf("exit %d, left %s\n%s", code, got, out)
	}
	for _, said := range []string{
		"podman: removed container " + fake.ID("a"), "podman: removed image " + fake.ID("a"), "podman: removed image " + fake.ID("f"),
		"image " + fake.ID("g") + " stays (localhost/keep/model:latest)",
		// An image with more than one name goes as well: every name but the
		// last goes first, and the log says which, so that a person can put
		// them back. The last one goes with the image.
		"image " + fake.ID("h") + ": the name one:latest is gone (put it back: podman tag " + fake.ID("h") + " one:latest)",
		"podman: removed image " + fake.ID("h") + `, with the names ["two:latest"]`,
	} {
		if !strings.Contains(out, said) {
			t.Errorf("no %q in\n%s", said, out)
		}
	}
	h.wantAll(t, out) // Podman only
	for _, line := range h.fakes.Ran {
		if strings.Contains(line, "force") || strings.Contains(line, "prune") && !strings.Contains(line, "rmi --no-prune ") {
			t.Errorf("ran %q", line)
		}
	}
}

// Between two looks at the engine, a job or a person may change anything.
func TestWhatChangesDuringASweepOfPodmanStays(t *testing.T) {
	for name, c := range map[string]struct {
		before string // the command before which it happens
		times  int    // and the how manieth of them
		change func(h *host)
	}{
		"a container starts": {"container inspect", 1, func(h *host) {
			h.fakes.Podman.Containers = append(h.fakes.Podman.Containers, container("n", "a", "running", time.Now()))
		}},
		"a container uses the image at the last moment": {"rmi", 1, func(h *host) {
			h.fakes.Podman.Containers = append(h.fakes.Podman.Containers, container("n", "a", "running", time.Now()))
		}},
		"a tag protects the image": {"image inspect", 2, func(h *host) { h.fakes.Podman.Images[0].Tags = []string{"localhost/keep/a:latest"} }},
		"the image is built again": {"image inspect", 2, func(h *host) { h.fakes.Podman.Images[0].Created = time.Now() }},
		"a job starts":             {"image inspect", 1, func(h *host) { h.fakes.Jobs = jobs(foreignJob) }},
	} {
		t.Run(name, func(t *testing.T) {
			h := engineHost(t, []fake.Container{container("z", "z", "running", aged)}, []fake.Image{image("a", aged), image("z", aged)})
			seen := 0
			h.fakes.Podman.Before = func(command string) {
				if strings.HasPrefix(command, c.before+" ") {
					if seen++; seen == c.times {
						c.change(h)
					}
				}
			}
			out, code := h.run(t)
			if code != 0 || seen < c.times || !strings.Contains(h.left(), "image a") {
				t.Errorf("exit %d after %d times, left %s\n%s", code, seen, h.left(), out)
			}
		})
	}
}

// Between the last look and the removal nobody looks again, so Podman itself is
// the last guard: it refuses an image with two names, and one that a container
// uses. The guard holds only while the image still carries a name of its own,
// and an image that stays must not come out of the sweep without one.
func TestAChangeAfterTheLastLookLeavesTheImageAndAName(t *testing.T) {
	for name, c := range map[string]struct {
		names  []string
		change func(h *host)
		keeps  string
	}{
		"a tag protects an image with one name": {[]string{"one:1"}, func(h *host) {
			h.fakes.Podman.Images[0].Tags = append(h.fakes.Podman.Images[0].Tags, "localhost/keep/model:1")
		}, "localhost/keep/model:1"},
		"a tag protects an image with two names": {[]string{"one:1", "two:2"}, func(h *host) {
			h.fakes.Podman.Images[0].Tags = append(h.fakes.Podman.Images[0].Tags, "localhost/keep/model:1")
		}, "localhost/keep/model:1"},
		"a container starts on an image with one name": {[]string{"one:1"}, func(h *host) {
			h.fakes.Podman.Containers = append(h.fakes.Podman.Containers, container("n", "a", "running", time.Now()))
		}, "one:1"},
		"a container starts on an image with two names": {[]string{"one:1", "two:2"}, func(h *host) {
			h.fakes.Podman.Containers = append(h.fakes.Podman.Containers, container("n", "a", "running", time.Now()))
		}, "two:2"},
	} {
		t.Run(name, func(t *testing.T) {
			h := engineHost(t, nil, []fake.Image{image("a", aged, c.names...)})
			looks, changed := 0, false
			h.fakes.Podman.Before = func(command string) {
				if strings.HasPrefix(command, "image inspect ") {
					looks++
					return
				}
				if looks == 2 && !changed {
					changed = true
					c.change(h)
				}
			}
			out, code := h.run(t)
			if code != 0 || !changed || !strings.Contains(h.left(), "image a") {
				t.Fatalf("exit %d, changed %v, left %s\n%s", code, changed, h.left(), out)
			}
			if tags := h.fakes.Podman.Images[0].Tags; !slices.Contains(tags, c.keeps) {
				t.Errorf("the image stays with the names %q, without %s\n%s", tags, c.keeps, out)
			}
		})
	}
}

func TestAJobKeepsAContainerUnlessForced(t *testing.T) {
	for forced, want := range map[string]string{"0": "container a, image a", "1": ""} {
		h := engineHost(t, []fake.Container{container("a", "a", "exited", aged)}, []fake.Image{image("a", aged)})
		h.env["RUNNER_GC_FORCE"] = forced
		h.fakes.Podman.Before = func(command string) {
			if strings.HasPrefix(command, "ps ") {
				h.fakes.Jobs = jobs(foreignJob)
			}
		}
		if out, _ := h.run(t); h.left() != want {
			t.Errorf("RUNNER_GC_FORCE=%s: left %s\n%s", forced, h.left(), out)
		}
	}
}

func TestADryRunOfPodmanOnlySays(t *testing.T) {
	h := engineHost(t, []fake.Container{container("a", "a", "exited", aged)}, []fake.Image{image("a", aged), image("f", aged)})
	h.env["RUNNER_GC_DRY_RUN"] = "1"
	out, _ := h.run(t)
	if h.left() != "container a, image a, image f" {
		t.Errorf("left %s", h.left())
	}
	// Image a is still in use, because its container is still there.
	for said, want := range map[string]bool{"container " + fake.ID("a"): true, "image " + fake.ID("f"): true, "image " + fake.ID("a"): false} {
		if got := strings.Contains(out, "DRY-RUN: podman: would remove "+said); got != want {
			t.Errorf("says %q: %v\n%s", said, got, out)
		}
	}
}

func TestAnAnswerThatCannotBeTrustedKeepsEverything(t *testing.T) {
	inspectImage, inspectContainer := "podman image inspect "+fake.ID("a"), "podman container inspect "+fake.ID("c")
	for name, c := range map[string]struct {
		answers map[string]fake.Answer
		says    string
	}{
		"an old Podman":        {map[string]fake.Answer{"podman --version": {Out: "podman version 4.9.0\n"}}, "version 5 or newer is needed"},
		"a Podman that fails":  {map[string]fake.Answer{"podman --version": {Err: "lstat /run/user/1000: no such file or directory\n", Code: 1}}, "podman: `podman --version` failed with 1: lstat /run/user/1000: no such file or directory; everything stays"},
		"an old engine":        {map[string]fake.Answer{"podman info --format json": {Out: strings.ReplaceAll(engine, `"Version":"5`, `"Version":"4`)}}, "older than 5"},
		"no engine":            {map[string]fake.Answer{"podman info --format json": {Code: 125}}, "does not say what it is"},
		"no list":              {map[string]fake.Answer{"podman ps --all --quiet --no-trunc": {Code: 125}}, "cannot list the containers"},
		"a strange list":       {map[string]fake.Answer{"podman ps --all --quiet --no-trunc": {Out: "Error: x\n"}}, "is not a container ID"},
		"a silent container":   {map[string]fake.Answer{inspectContainer: {Code: 125}}, "every image stays"},
		"no list of images":    {map[string]fake.Answer{"podman images --quiet --no-trunc": {Code: 125}}, "cannot list the images"},
		"an image that is odd": {map[string]fake.Answer{inspectImage: {Out: `{"Id":"x"}`}}, "done"},
	} {
		h := engineHost(t, []fake.Container{container("c", "c", "running", aged)}, []fake.Image{image("a", aged), image("c", aged)})
		for line, answer := range c.answers {
			h.fakes.Answers[line] = answer
		}
		out, code := h.run(t)
		if code != 0 || h.left() != "container c, image a, image c" || !strings.Contains(out, c.says) {
			t.Errorf("%s: exit %d, left %s\n%s", name, code, h.left(), out)
		}
	}
}

func TestAContainerThatCannotBeReadSaysWhy(t *testing.T) {
	for want, answer := range map[string]fake.Answer{
		"failed with 125: Error: no such container": {Err: "Error: no such container\ndetails\n", Code: 125},
		"failed with -1": {Code: -1}, // stopped at the limit, without a word
	} {
		h := engineHost(t, []fake.Container{container("c", "c", "running", aged)}, []fake.Image{image("a", aged)})
		h.fakes.Answers["podman container inspect "+fake.ID("c")] = answer
		out, code := h.run(t)
		line := "podman: container " + fake.ID("c") + ": `podman container inspect` " + want + "; every image stays\n"
		if code != 0 || h.left() != "container c, image a" || !strings.Contains(out, line) {
			t.Errorf("exit %d, left %s, no %q in\n%s", code, h.left(), line, out)
		}
	}
}

func TestAnAnswerCountsForNothingWhenPodmanFailed(t *testing.T) {
	for _, command := range []string{
		"--version", "info --format json", "ps --all --quiet --no-trunc", "images --quiet --no-trunc",
		"container inspect " + fake.ID("c"), "image inspect " + fake.ID("a"),
	} {
		h := engineHost(t, []fake.Container{container("c", "c", "exited", aged)}, []fake.Image{image("a", aged)})
		if command == "image inspect "+fake.ID("a") {
			h.fakes.Podman.Containers = nil
		}
		before := h.left()
		answer, _, _ := h.fakes.Output(0, "podman", strings.Fields(command)...)
		if answer == "" {
			t.Fatalf("%s: the fake says nothing", command)
		}
		h.fakes.Answers["podman "+command] = fake.Answer{Out: answer, Code: 125}
		out, code := h.run(t)
		// The containers are read before the images are listed.
		if command == "images --quiet --no-trunc" {
			before = "image a"
		}
		if code != 0 || h.left() != before {
			t.Errorf("%s: exit %d, left %s\n%s", command, code, h.left(), out)
		}
	}
}

// An engine that breaks in the middle leaves the other images alone.
func TestAnEngineThatBreaksStopsTheSweepOfPodman(t *testing.T) {
	h := engineHost(t, nil, []fake.Image{image("a", aged), image("b", aged)})
	lists := 0
	h.fakes.Podman.Before = func(command string) {
		if strings.HasPrefix(command, "ps ") {
			if lists++; lists == 3 { // for the containers, for image a, and now for image b
				h.fakes.Podman.Containers = []fake.Container{{ID: "nothex"}}
			}
		}
	}
	if out, _ := h.run(t); h.left() != "container nothex, image b" || !strings.Contains(out, "the other images stay") {
		t.Errorf("left %s\n%s", h.left(), out)
	}
}

func TestRootSweepsThePodmanOfEachRunnerAsItsUser(t *testing.T) {
	for name, c := range map[string]struct {
		code int
		err  error
		says string
	}{
		"it works":  {0, nil, "podman: as ci, for the engine of that user"},
		"it fails":  {3, nil, "the sweep as ci failed with 3 (non-fatal)"},
		"who is it": {0, errors.New("no such user"), "is unknown: no such user"},
	} {
		h, second := newHost(t), newHost(t)
		h.installsAt = append(h.installsAt, second.installsAt...) // of the same user, who is asked once
		h.user = 0
		var asked []int
		h.lookUp = func(id int) (name, home string, err error) {
			asked = append(asked, id)
			return "ci", "/home/ci", c.err
		}
		installs := (&runnerSweep{machine: h.machine, out: new(strings.Builder)}).installs()
		owner := installs[0].Owner()
		for _, install := range installs {
			install.Close()
		}
		if owner == 0 {
			t.Skip("the files of this test belong to root")
		}
		line := fmt.Sprintf("runuser -u ci -- env -u CONTAINER_HOST -u CONTAINER_CONNECTION HOME=/home/ci"+
			" XDG_RUNTIME_DIR=/run/user/%d RUNNER_GC_PODMAN_ONLY=1 /usr/local/bin/disk-gc runner", owner)
		h.fakes.Answers[line] = fake.Answer{Out: "from the engine of ci\n", Code: c.code}
		out, code := h.run(t)
		if code != 0 || !strings.Contains(out, c.says) || !slices.Equal(asked, []int{owner}) {
			t.Errorf("%s: exit %d, asked for %v\n%s", name, code, asked, out)
		}
		if ran := slices.Contains(h.fakes.Ran, line); ran != (c.err == nil) {
			t.Errorf("%s: ran %q", name, h.fakes.Ran)
		}
		if len(h.there()) != 0 {
			t.Errorf("%s: the rest of the sweep did not go on: %q", name, h.there())
		}
	}
}

// A name that nobody saw belongs to somebody else, so the image keeps every
// name it has. Only a sweep that saw every name may take them away.
func TestAnImageThatGainedANameKeepsAllOfThem(t *testing.T) {
	h := engineHost(t, nil, []fake.Image{image("a", aged, "one:1")})
	seen := 0
	h.fakes.Podman.Before = func(command string) {
		if strings.HasPrefix(command, "image inspect ") {
			if seen++; seen == 2 {
				h.fakes.Podman.Images[0].Tags = []string{"one:1", "two:2"}
			}
		}
	}
	out, code := h.run(t)
	if code != 0 || h.left() != "image a" || !slices.Equal(h.fakes.Podman.Images[0].Tags, []string{"one:1", "two:2"}) {
		t.Errorf("exit %d, left %s, names %q\n%s", code, h.left(), h.fakes.Podman.Images[0].Tags, out)
	}
	if !strings.Contains(out, "carries the name two:2, which the look did not see") {
		t.Errorf("does not say which name\n%s", out)
	}
}

// The last wait comes before the second look, and the second look directly
// before the first name goes: whatever started in between is still seen.
func TestTheSecondLookSitsBetweenTheWaitAndTheFirstName(t *testing.T) {
	h := engineHost(t, nil, []fake.Image{image("a", aged, "one:1", "two:2")})
	var order []string
	h.fakes.Jobs = func(int) fake.Answer {
		order = append(order, "the wait")
		return fake.Answer{Out: noJob}
	}
	h.fakes.Podman.Before = func(command string) {
		for _, part := range []string{"ps ", "image inspect ", "untag ", "rmi "} {
			if strings.HasPrefix(command, part) {
				order = append(order, strings.TrimSpace(part))
			}
		}
	}
	if out, code := h.run(t); code != 0 || h.left() != "" {
		t.Errorf("exit %d, left %s\n%s", code, h.left(), out)
	}
	at := slices.Index(order, "untag")
	if at < 4 || !slices.Equal(order[at-3:at], []string{"the wait", "ps", "image inspect"}) {
		t.Errorf("the order was %q", order)
	}
}

// Podman says why it refused, and a person needs that reason.
func TestWhatPodmanComplainedAboutIsInTheLog(t *testing.T) {
	h := engineHost(t, nil, []fake.Image{image("a", aged, "one:1")})
	h.fakes.Answers["podman rmi --no-prune "+fake.ID("a")] = fake.Answer{
		Err:  "Error: image is in use by a container\ntime=\"2026-12-24\" level=error\n",
		Code: 2,
	}
	out, _ := h.run(t)
	if !strings.Contains(out, "stays; Podman: Error: image is in use by a container") || strings.Contains(out, "level=error") {
		t.Errorf("the reason is not one line\n%s", out)
	}
}

// Podman can refuse to take a name away, for one because the disk is full. The
// sweep then leaves the image with that name and with every name after it. It
// must not even ask for the image: Podman would refuse only because two names
// are left.
func TestARefusedUntagKeepsTheImageAndTheNamesThatAreLeft(t *testing.T) {
	names := []string{"one:1", "two:2", "three:3", "four:4"} // the last one would go with the image
	const reason = "Error: open images.json: no space left on device"
	for at, which := range []string{"the first", "a middle one", "the last"} {
		t.Run(which, func(t *testing.T) {
			h := engineHost(t, nil, []fake.Image{image("a", aged, slices.Clone(names)...)})
			h.fakes.Answers["podman untag "+fake.ID("a")+" "+names[at]] = fake.Answer{Err: reason + "\n", Code: 125}
			out, code := h.run(t)
			if h.left() != "image a" {
				t.Fatalf("exit %d, left %q\n%s", code, h.left(), out)
			}
			if tags := h.fakes.Podman.Images[0].Tags; !slices.Equal(tags, names[at:]) {
				t.Errorf("the image stays with the names %q, not with %q\n%s", tags, names[at:], out)
			}
			if slices.ContainsFunc(h.fakes.Ran, func(line string) bool { return strings.HasPrefix(line, "podman rmi ") }) {
				t.Errorf("asked Podman to remove the image: %q", h.fakes.Ran)
			}
			if said := "image " + fake.ID("a") + " keeps the name " + names[at] + " and stays; Podman: " + reason + "\n"; !strings.Contains(out, said) {
				t.Errorf("no %q in\n%s", said, out)
			}
		})
	}
}
