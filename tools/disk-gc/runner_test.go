package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/fake"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/folders"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
)

// The process of a sweep in these tests, and the lists that ps prints around it.
const (
	sweepPID   = 77
	noJob      = "1 0 systemd\n50 1 Runner.Listener\n77 1 disk-gc\n"
	foreignJob = "1 0 systemd\n60 1 Runner.Worker\n77 1 disk-gc\n"
	ownJob     = "1 0 systemd\n60 1 Runner.Worker\n70 60 bash\n77 70 disk-gc\n"
	twoJobs    = "1 0 systemd\n60 1 Runner.Worker\n61 1 Runner.Worker\n77 60 disk-gc\n"
	noList     = "77 1 disk-gc\n"
)

const engine = `{"host":{"serviceIsRemote":false},"version":{"Version":"5.6.2","APIVersion":"5.6.2"}}`

// host is a machine with one runner, whose files are real and lie below a
// temporary folder.
type host struct {
	machine
	fakes   *fake.Programs
	env     map[string]string
	install string
	old     []string // what an idle sweep deletes, from the folder of the runner
	kept    []string
	elapsed time.Duration // how far the clock of the machine is ahead
}

func age(t *testing.T, path string, by time.Duration) {
	t.Helper()
	then := time.Now().Add(-by)
	if err := os.Chtimes(path, then, then); err != nil {
		t.Fatal(err)
	}
}

func newHost(t *testing.T) *host {
	t.Helper()
	root := t.TempDir()
	h := &host{env: map[string]string{}, install: filepath.Join(root, "home", "ci", "actions-runner")}
	h.fakes = &fake.Programs{
		JobQuestion: strings.Join(runner.JobQuestion(), " "),
		Jobs:        func(int) fake.Answer { return fake.Answer{Out: noJob} },
		Answers:     map[string]fake.Answer{},
	}
	h.machine = machine{
		programs: h.fakes, goos: "linux", self: "/usr/local/bin/disk-gc", pid: sweepPID, user: os.Getuid(),
		processes:  askProcesses,
		env:        func(name string) string { return h.env[name] },
		clock:      func() time.Time { return time.Now().Add(h.elapsed) },
		free:       func(string) (free, total uint64, err error) { return 3 << 30, 9 << 30, nil },
		lookUp:     func(int) (name, home string, err error) { return "", "", errors.New("nobody asked") },
		installsAt: []string{filepath.Join(root, "home", "*", "actions-runner*"), filepath.Join(root, "opt", "actions-runner*")},
	}
	h.old = []string{
		"_diag/old.log", "_diag/pages/old.log", "bin.2.1", "externals.2.1", "actions-runner-linux-x64-2.1.tar.gz",
		"_work/_update", "_work/_tool/go/1.25.0", "_work/cold",
	}
	h.kept = []string{
		"config.sh", "config.cmd", ".runner", "_diag/new.log", "bin.2.2/x", "externals.2.2/x",
		"_work/_tool/go/1.25.11/x64.complete", "_work/_tool/go/1.26.1/x64.complete",
		"_work/hot/hot/x", "_work/stamped/" + stamp, "_work/_temp/x",
	}
	for _, name := range []string{
		"_diag/old.log", "_diag/pages/old.log", "actions-runner-linux-x64-2.1.tar.gz", "bin.2.1/x", "externals.2.1/x",
		"_work/_update/x", "_work/_tool/go/1.25.0/x64.complete", "_work/cold/cold/x",
	} {
		put(t, h.at(name))
	}
	for _, name := range h.kept {
		put(t, h.at(name))
	}
	link(t, h.at("bin.2.2"), h.at("bin"))
	link(t, h.at("externals.2.2"), h.at("externals"))
	for _, name := range append([]string{"bin.2.2", "externals.2.2", "_work/stamped", "_work/_temp"}, h.old...) {
		age(t, h.at(name), 8*24*time.Hour)
	}
	return h
}

func (h *host) at(name string) string { return filepath.Join(h.install, filepath.FromSlash(name)) }

func (h *host) run(t *testing.T, args ...string) (out string, code int) {
	t.Helper()
	var stdout, stderr strings.Builder
	code = run(append([]string{"runner"}, args...), h.machine, &stdout, &stderr)
	for _, name := range h.kept {
		if _, err := os.Stat(h.at(name)); err != nil {
			t.Errorf("gone, and still needed: %v", err)
		}
	}
	if stderr.String() != "" {
		t.Errorf("on stderr: %s", stderr.String())
	}
	return stdout.String(), code
}

// there lists what an idle sweep would delete and is in its place.
func (h *host) there() (names []string) {
	for _, name := range h.old {
		if exists(h.at(name)) {
			names = append(names, name)
		}
	}
	return names
}

func (h *host) wantAll(t *testing.T, out string) {
	t.Helper()
	if got := h.there(); !slices.Equal(got, h.old) {
		t.Errorf("only %q is still there\n%s", got, out)
	}
}

func (h *host) wantNoTrash(t *testing.T) {
	t.Helper()
	for _, dir := range []string{"", "_work"} {
		if exists(h.at(dir + "/" + cleanup.Trash)) {
			t.Errorf("a trash is left in %q", dir)
		}
	}
}

func jobs(list string) func(int) fake.Answer {
	return func(int) fake.Answer { return fake.Answer{Out: list} }
}

func TestAnIdleSweepDeletesWhatTheRunnerNoLongerNeeds(t *testing.T) {
	h := newHost(t)
	out, code := h.run(t)
	if left := h.there(); code != 0 || len(left) != 0 || strings.Contains(out, "SKIP") {
		t.Errorf("exit %d, still there %q\n%s", code, left, out)
	}
	h.wantNoTrash(t)
	for _, want := range []string{
		"start (retention=2h0m0s) — / : 3.0G free of 9.0G", "toolcache: removed _tool/go/1.25.0 (", "workspaces: removed cold (", "done — ",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

func TestAJobOrADoubtStopsASweep(t *testing.T) {
	for name, c := range map[string]struct {
		answer fake.Answer
		says   string
	}{
		"a job":           {fake.Answer{Out: foreignJob}, "SKIP: a runner job is executing"},
		"the own job":     {fake.Answer{Out: ownJob}, "SKIP: a runner job is executing"},
		"no whole list":   {fake.Answer{Out: noList}, "SKIP: cannot tell"},
		"ps does not run": {fake.Answer{Code: -1}, "SKIP: cannot tell"},
	} {
		h := newHost(t)
		h.fakes.Jobs = func(int) fake.Answer { return c.answer }
		out, code := h.run(t)
		if code != 0 || !strings.Contains(out, c.says) || strings.Contains(out, "start (") {
			t.Errorf("%s: exit %d\n%s", name, code, out)
		}
		h.wantAll(t, out)
	}
}

// Wherever a job starts, each folder is in its place or gone, and never torn.
func TestAJobThatStartsDuringASweepLosesNothing(t *testing.T) {
	idle := newHost(t)
	idle.run(t)
	last := idle.fakes.Checks
	if last != 11 { // one before the start, and two for each of five folders
		t.Fatalf("%d checks", last)
	}
	folderOf := map[string]int{"bin.2.1": 3, "externals.2.1": 5, "_work/_tool/go/1.25.0": 7, "_work/_update": 9, "_work/cold": 11}
	for start := 2; start <= last; start++ {
		t.Run(strconv.Itoa(start), func(t *testing.T) {
			h := newHost(t)
			h.fakes.Jobs = func(check int) fake.Answer {
				if check < start {
					return fake.Answer{Out: noJob}
				}
				return fake.Answer{Out: foreignJob}
			}
			out, code := h.run(t)
			if code != 0 || !strings.Contains(out, ": SKIP (a runner job is executing") {
				t.Errorf("exit %d\n%s", code, out)
			}
			for name, second := range folderOf {
				if got, want := len(files(h.at(name))) > 0, start <= second; got != want {
					t.Errorf("%s is there: %v, want %v\n%s", name, got, want, out)
				}
			}
			h.wantNoTrash(t)
		})
	}
}

func TestTheHookStampsItsWorkspaceBeforeAnythingCanStopIt(t *testing.T) {
	for name, c := range map[string]struct {
		list string
		env  map[string]string
		says string
	}{
		"its own job":     {ownJob, nil, "done"},
		"another job":     {twoJobs, nil, "SKIP: a runner job"},
		"a wrong setting": {ownJob, map[string]string{"RUNNER_GC_RETENTION": "soon"}, "nothing deleted: RUNNER_GC_RETENTION"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			h.fakes.Jobs = jobs(c.list)
			h.env = map[string]string{"GITHUB_REPOSITORY": "owner/cold"}
			for key, value := range c.env {
				h.env[key] = value
			}
			out, code := h.run(t, "--job-end")
			if code != 0 || !strings.Contains(out, c.says) || !exists(h.at("_work/cold/"+stamp)) || !exists(h.at("_work/cold/cold/x")) {
				t.Errorf("exit %d\n%s", code, out)
			}
			if c.says != "done" {
				h.wantAll(t, out)
			} else if left := h.there(); !slices.Equal(left, []string{"_work/cold"}) {
				t.Errorf("still there: %q", left)
			}
			// The next sweep, without the job, counts from the stamp.
			h.env, h.fakes.Jobs = map[string]string{}, jobs(noJob)
			if out, _ := h.run(t); !exists(h.at("_work/cold/cold/x")) {
				t.Errorf("the stamp did not keep the workspace\n%s", out)
			}
		})
	}
}

func TestAWrongSettingDeletesNothing(t *testing.T) {
	for _, retention := range []string{"soon", "-1h", "1152921504606846976d", "2 h"} {
		h := newHost(t)
		h.env["RUNNER_GC_RETENTION"] = retention
		out, code := h.run(t)
		if code != 2 || !strings.Contains(out, "nothing deleted: RUNNER_GC_RETENTION") {
			t.Errorf("%s: exit %d\n%s", retention, code, out)
		}
		h.wantAll(t, out)
	}
	h := newHost(t)
	if out, code := h.run(t, "--force"); code != 2 || !strings.Contains(out, "unknown arguments") {
		t.Errorf("exit %d\n%s", code, out)
	}
	h.wantAll(t, "")
}

func TestADryRunSaysEverythingAndChangesNothing(t *testing.T) {
	h := newHost(t)
	h.user = 0
	h.lookUp = func(int) (name, home string, err error) { return "ci", "/home/ci", nil }
	h.env = map[string]string{"RUNNER_GC_DRY_RUN": "1", "GITHUB_REPOSITORY": "owner/hot"}
	for _, line := range []string{"apt-get", "journalctl", "fstrim"} {
		h.fakes.Answers[line] = fake.Answer{}
	}
	put(t, h.at(cleanup.Trash+"/0/left/x"))
	before := files(h.install)
	out, code := h.run(t, "--job-end")
	for _, want := range []string{
		"would clear " + filepath.Join(h.install, cleanup.Trash) + " (",
		"_diag: would remove 2 file(s)", "runner: would remove bin.2.1 (", "runner: would remove externals.2.1 (", "runner: would remove 1 file(s)",
		"runner: would remove _update (", "toolcache: would remove _tool/go/1.25.0 (", "workspaces: would remove cold (",
		`would run ["apt-get" "clean"]`, `would run ["journalctl" "--vacuum-size=200M"]`, `would run ["fstrim" "/"]`,
	} {
		if !strings.Contains(out, "DRY-RUN: "+want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	if after := files(h.install); code != 0 || !slices.Equal(before, after) {
		t.Errorf("exit %d, now holds %q", code, after)
	}
	for _, line := range h.fakes.Ran {
		if !strings.HasPrefix(line, "runuser ") {
			t.Errorf("ran %q", line)
		}
	}
}

func TestOnlyOneSweepWorksOnARunner(t *testing.T) {
	h := newHost(t)
	other, err := folders.Open(h.install)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	release, err := other.Lock()
	if err != nil {
		t.Fatal(err)
	}
	out, code := h.run(t)
	if code != 0 || !strings.Contains(out, "SKIP (another sweep is running)") {
		t.Errorf("exit %d\n%s", code, out)
	}
	h.wantAll(t, out)
	release()
	if out, _ := h.run(t); len(h.there()) != 0 {
		t.Errorf("still there: %q\n%s", h.there(), out)
	}
}

func TestWhatAnInterruptedSweepLeftGoesWithTheNextIdleOne(t *testing.T) {
	h := newHost(t)
	left := []string{h.at(cleanup.Trash + "/0/bin.2.0/x"), h.at("_work/" + cleanup.Trash + "/0/repo/x")}
	for _, path := range left {
		put(t, path)
	}
	h.fakes.Jobs = func(check int) fake.Answer {
		return fake.Answer{Out: map[bool]string{true: noJob, false: foreignJob}[check == 1]}
	}
	if out, _ := h.run(t); !exists(left[0]) || !exists(left[1]) {
		t.Errorf("the leftover did not wait for the job\n%s", out)
	}
	h.fakes.Jobs = jobs(noJob)
	out, _ := h.run(t)
	h.wantNoTrash(t)
	for _, trash := range []string{h.at(cleanup.Trash), h.at("_work/" + cleanup.Trash)} {
		if !strings.Contains(out, "cleared: "+trash+"\n") {
			t.Errorf("nobody said that %s is cleared\n%s", trash, out)
		}
	}
}

func TestAWorkspaceInUseStays(t *testing.T) {
	for _, variable := range []string{"RUNNER_WORKSPACE", "GITHUB_WORKSPACE"} {
		h := newHost(t)
		h.env[variable] = h.at("_work/cold")
		if out, _ := h.run(t); !slices.Equal(h.there(), []string{"_work/cold"}) {
			t.Errorf("%s: still there %q\n%s", variable, h.there(), out)
		}
	}
}

func TestARunnerThatIsNoRunnerKeepsItsFolders(t *testing.T) {
	for _, instead := range []string{"", ".runner/"} {
		h := newHost(t)
		h.kept = nil
		for _, name := range []string{".runner", "bin"} {
			if err := os.Remove(h.at(name)); err != nil {
				t.Fatal(err)
			}
		}
		if instead != "" {
			put(t, h.at(instead+"x"))
		}
		// Without the link the runner may live in any bin.*, without the file
		// .runner the folder may be anything. The archive of the installer is
		// no part of the runner, so it goes either way.
		want := []string{"bin.2.1", "externals.2.1", "_work/_update", "_work/cold"}
		if out, _ := h.run(t); !slices.Equal(h.there(), want) || !strings.Contains(out, "has no .runner") {
			t.Errorf("%q: still there %q\n%s", instead, h.there(), out)
		}
	}
}

func TestAWorkspaceWhoseStampCannotBeReadStays(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("no permission stops this user")
	}
	h := newHost(t)
	put(t, h.at("_work/cold/"+stamp))
	age(t, h.at("_work/cold"), 8*24*time.Hour)
	// Such a folder can still be renamed.
	if err := os.Chmod(h.at("_work/cold"), 0o200); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(h.at("_work/cold"), 0o700) }) //nolint:gosec // G302: a folder needs the x
	if out, _ := h.run(t); !slices.Equal(h.there(), []string{"_work/cold"}) || !strings.Contains(out, "the last use of cold is unknown") {
		t.Errorf("still there %q\n%s", h.there(), out)
	}
}

func TestTheHookStampsNoWorkspaceThroughALink(t *testing.T) {
	for path, target := range map[string]string{"_work/linked": "cold", "_work/linked/" + stamp: "../cold/" + stamp} {
		h := newHost(t)
		if err := os.MkdirAll(filepath.Dir(h.at(path)), 0o750); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, h.at(path)); err != nil {
			t.Skipf("this user may not make a symbolic link: %v", err)
		}
		h.env["GITHUB_REPOSITORY"] = "owner/linked"
		if out, code := h.run(t, "--job-end"); code != 0 || len(h.there()) != 0 || !strings.Contains(out, "linked is not stamped") {
			t.Errorf("%s: exit %d, still there %q\n%s", path, code, h.there(), out)
		}
	}
}

func TestAWorkFolderOnAnotherDiskIsSwept(t *testing.T) {
	h := newHost(t)
	elsewhere := filepath.Join(t.TempDir(), "work")
	if err := os.Rename(h.at("_work"), elsewhere); err != nil {
		t.Fatal(err)
	}
	link(t, elsewhere, h.at("_work"))
	h.env["RUNNER_WORKSPACE"] = filepath.Join(elsewhere, "cold") // the runner may give the path without the link
	if out, _ := h.run(t); !slices.Equal(h.there(), []string{"_work/cold"}) {
		t.Errorf("still there %q\n%s", h.there(), out)
	}
	h.env = map[string]string{}
	if out, _ := h.run(t); len(h.there()) != 0 {
		t.Errorf("still there %q\n%s", h.there(), out)
	}
}

func TestAUserLeavesTheRunnerOfAnotherUserAlone(t *testing.T) {
	h := newHost(t)
	h.user = 4242
	out, code := h.run(t)
	if code != 0 {
		t.Errorf("exit %d", code)
	}
	h.wantAll(t, out)
}

func TestANamedInstallIsTheOnlyOne(t *testing.T) {
	h, other := newHost(t), newHost(t)
	h.installsAt = append(h.installsAt, other.installsAt...)
	h.env["RUNNER_GC_ROOT"] = other.install
	out, _ := h.run(t)
	h.wantAll(t, out)
	if left := other.there(); len(left) != 0 {
		t.Errorf("still there: %q\n%s", left, out)
	}
	h.env = map[string]string{}
	if h.run(t); len(h.there()) != 0 {
		t.Errorf("without a name: %q", h.there())
	}
}

// To try a sweep on a made-up runner while a real job runs, a person has to
// name it, and to say that no job uses it.
func TestOnlyWorkspacesOfANamedInstallGoUnderAJob(t *testing.T) {
	everything := []string{"RUNNER_GC_FORCE", "RUNNER_GC_ROOT", "RUNNER_GC_ALLOW_BUSY"}
	for _, missing := range append([]string{""}, everything...) {
		h := newHost(t)
		h.fakes.Jobs = jobs(foreignJob)
		h.env = map[string]string{"RUNNER_GC_FORCE": "1", "RUNNER_GC_ROOT": h.install, "RUNNER_GC_ALLOW_BUSY": "1"}
		delete(h.env, missing)
		out, _ := h.run(t)
		if gone := !exists(h.at("_work/cold")); gone != (missing == "") {
			t.Errorf("without %q the workspace is gone: %v\n%s", missing, gone, out)
		}
		for _, name := range []string{"bin.2.1", "_work/_tool/go/1.25.0", "_work/_update"} {
			if !exists(h.at(name)) {
				t.Errorf("without %q: %s went under a job", missing, name)
			}
		}
	}
}

func TestOnlyRootFreesWhatBelongsToTheSystem(t *testing.T) {
	commands := []string{"apt-get clean", "journalctl --vacuum-size=50M", "fstrim /"}
	for name, c := range map[string]struct {
		user int
		code int
		want []string
	}{"root": {0, 0, commands}, "root, all fail": {0, 1, commands}, "a user": {os.Getuid(), 0, nil}} {
		if name == "a user" && c.user == 0 {
			continue
		}
		h := newHost(t)
		h.user = c.user
		h.lookUp = func(int) (name, home string, err error) { return "ci", "/home/ci", nil }
		h.env["RUNNER_GC_JOURNAL_MAX"] = "50M"
		for _, line := range commands {
			h.fakes.Answers[line] = fake.Answer{Code: c.code}
		}
		out, code := h.run(t)
		ran := slices.DeleteFunc(slices.Clone(h.fakes.Ran), func(line string) bool { return strings.HasPrefix(line, "runuser ") })
		if code != 0 || !slices.Equal(ran, c.want) || strings.Contains(out, "apt-get: failed with 1 (non-fatal)") != (c.code == 1) {
			t.Errorf("%s: exit %d, ran %q\n%s", name, code, ran, out)
		}
	}
}

func TestAHomeIsNeededForTheCachesAlone(t *testing.T) {
	h := newHost(t) // systemd starts the sweep of root without HOME
	if out, code := h.run(t); code != 0 || len(h.there()) != 0 {
		t.Errorf("exit %d\n%s", code, out)
	}
	if got := searchPath("", "/usr/bin"); got != "/usr/bin" {
		t.Errorf("a PATH below the current folder: %q", got)
	}
}

// wsl is the command that sweeps the runner of the distro, as the Windows
// side starts it.
const wsl = `wsl.exe -d Ubuntu-26.04 -u root -e env RUNNER_GC_RETENTION=3h sh -c exec "$(wslpath -u "$0")" runner C:/repo/output/disk-gc/disk-gc-linux`

// windows turns the host into a Windows machine with its own runner, whose
// home holds the programs that bun renamed aside.
func (h *host) windows(t *testing.T) {
	t.Helper()
	h.goos, h.linux = "windows", `C:\repo\output\disk-gc\disk-gc-linux`
	h.home = filepath.Dir(filepath.Dir(h.install)) // <root>/home
	h.env["RUNNER_GC_RETENTION"], h.env["RUNNER_GC_WSL_DISTRO"] = "3h", "Ubuntu-26.04"
	h.fakes.Answers[wsl] = fake.Answer{Out: "from the distro\n"}
	for _, name := range []string{"bun.exe.stale-old", "bun.exe.stale-new", "bun.exe"} {
		put(t, filepath.Join(h.home, ".bun", "bin", name))
	}
	age(t, filepath.Join(h.home, ".bun", "bin", "bun.exe.stale-old"), 25*time.Hour)
	for _, name := range []string{"_work/_temp/old/x", "_work/_temp/old.sh"} {
		put(t, h.at(name))
		age(t, h.at(name), 8*24*time.Hour)
	}
	for _, name := range []string{"_work/_temp/old", "_work/_temp/old.sh"} {
		age(t, h.at(name), 8*24*time.Hour)
		h.old = append(h.old, name)
	}
}

func TestWindowsSweepsTheDistroAndThenItsOwnRunner(t *testing.T) {
	for name, c := range map[string]struct{ distro, want int }{
		"the distro works": {0, 0}, "the distro fails": {5, 1},
	} {
		h := newHost(t)
		h.windows(t)
		h.fakes.Answers[wsl] = fake.Answer{Out: "from the distro\n", Code: c.distro}
		out, code := h.run(t)
		if code != c.want || !slices.Contains(h.fakes.Ran, wsl) {
			t.Errorf("%s: exit %d, ran %q\n%s", name, code, h.fakes.Ran, out)
		}
		// The distro goes first, so that the lines of the two do not mix.
		if strings.Index(out, "from the distro") > strings.Index(out, "start (retention") {
			t.Errorf("%s: the sides are mixed\n%s", name, out)
		}
		if left := h.there(); len(left) != 0 {
			t.Errorf("%s: still there %q\n%s", name, left, out)
		}
		bun := filepath.Join(h.home, ".bun", "bin")
		if exists(filepath.Join(bun, "bun.exe.stale-old")) || !exists(filepath.Join(bun, "bun.exe.stale-new")) {
			t.Errorf("%s: the litter of bun was swept wrongly\n%s", name, out)
		}
		h.wantNoTrash(t)
	}
	h := newHost(t)
	h.windows(t)
	h.env["RUNNER_GC_RETENTION"] = "soon"
	if out, code := h.run(t); code != 2 || len(h.fakes.Ran) != 0 {
		t.Errorf("a wrong setting: exit %d, ran %q\n%s", code, h.fakes.Ran, out)
	}
}

// The two stages that only Windows has wait for a job as every other one does.
func TestTheStagesOfWindowsWaitForAJob(t *testing.T) {
	h := newHost(t)
	h.windows(t)
	h.fakes.Jobs = jobs(foreignJob)
	bun := filepath.Join(h.home, ".bun", "bin", "bun.exe.stale-old")
	out, code := h.run(t)
	if code != 0 || !strings.Contains(out, "SKIP: a runner job is executing") {
		t.Errorf("exit %d\n%s", code, out)
	}
	h.wantAll(t, out)
	if !exists(bun) {
		t.Errorf("the litter of bun went under a job\n%s", out)
	}
	h.fakes.Jobs = jobs(noJob)
	out, _ = h.run(t)
	if left := h.there(); len(left) != 0 || exists(bun) {
		t.Errorf("still there %q\n%s", left, out)
	}
	for _, want := range []string{"scratch: removed _temp/old (", "scratch: removed 1 file(s), such as _temp/old.sh", "bun: removed 1 file(s)"} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

// The hook at the end of a job, and a sweep held to one install, stay on this
// side: waking the distro at every job would sweep it beside its own timer,
// and the install of another machine is not ours to sweep.
func TestOnlyASweepOfTheWholeMachineReachesTheDistro(t *testing.T) {
	for name, held := range map[string]bool{"the end of a job": false, "one install": true} {
		h := newHost(t)
		h.windows(t)
		var args []string
		if held {
			h.env["RUNNER_GC_ROOT"] = h.install
		} else {
			args = []string{"--job-end"}
		}
		out, code := h.run(t, args...)
		if code != 0 || slices.Contains(h.fakes.Ran, wsl) {
			t.Errorf("%s: exit %d, ran %q\n%s", name, code, h.fakes.Ran, out)
		}
		if strings.Contains(out, "WSL distro") {
			t.Errorf("%s: the distro is named\n%s", name, out)
		}
	}
}
