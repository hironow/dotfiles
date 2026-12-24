package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/fake"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/folders"
)

var (
	idle    = map[string]fake.Answer{"windows": {Out: "INFO: No tasks are running.\r\n"}, "linux": {Code: 1}}
	busy    = map[string]fake.Answer{"windows": {Out: `"Runner.Worker.exe","4242","Console","1","1,024 K"`}, "linux": {Out: "4242\n"}}
	unknown = map[string]fake.Answer{"windows": {Code: 1}, "linux": {Code: 3}}
)

// box is a machine whose folders are real and lie below a temporary folder,
// and whose programs are fakes.
type box struct {
	machine
	fakes  *fake.Programs
	env    map[string]string
	caches []string // every folder that an idle clean deletes
	kept   []string // files that it leaves alone
}

func put(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func newBox(t *testing.T, goos string) *box {
	t.Helper()
	return newBoxWith(t, goos, 99)
}

// newBoxWith fills only the first few of the listed caches.
func newBoxWith(t *testing.T, goos string, most int) *box {
	t.Helper()
	root := t.TempDir()
	b := &box{env: map[string]string{"DISK_GC_NO_WSL": "1"}}
	home, local := filepath.Join(root, "home"), filepath.Join(root, "local")
	modules, build := filepath.Join(home, "go", "pkg", "mod"), filepath.Join(home, "gobuild")
	b.fakes = &fake.Programs{
		JobQuestion: strings.Join(cleanup.Host{GOOS: goos}.JobQuestion(), " "),
		Jobs:        func(int) fake.Answer { return idle[goos] },
		Answers: map[string]fake.Answer{
			"mise prune --yes":          {},
			"go env GOMODCACHE GOCACHE": {Out: modules + "\n" + build + "\n"},
		},
	}
	b.machine = machine{
		programs: b.fakes, goos: goos, home: home, localAppData: local, linux: `C:\repo\output\disk-gc\disk-gc-linux`,
		env:  func(name string) string { return b.env[name] },
		free: func(string) (free, total uint64, err error) { return 3 << 30, 9 << 30, nil },
	}
	b.caches = []string{modules, filepath.Join(build, "00"), filepath.Join(build, "ff")}
	listed := cleanup.Host{GOOS: goos, Home: filepath.ToSlash(home), LocalAppData: filepath.ToSlash(local)}.DevCaches()
	for _, cache := range listed[:min(most, len(listed))] {
		b.caches = append(b.caches, filepath.FromSlash(cache))
	}
	for _, cache := range b.caches {
		put(t, filepath.Join(cache, "blob"))
		put(t, filepath.Join(cache, "sub", "blob"))
	}
	b.kept = []string{
		filepath.Join(build, "README"),
		filepath.Join(home, "go", "pkg", "sumdb", "x"),
		filepath.Join(home, ".cargo", "registry", "index", "x"),
		filepath.Join(home, ".cache", "huggingface", "hub", "models--org--name", "blob"),
		filepath.Join(home, ".cache", "other", "x"),
	}
	for _, path := range b.kept {
		put(t, path)
	}
	return b
}

func (b *box) run(t *testing.T, args ...string) (out string, code int) {
	t.Helper()
	var stdout, stderr strings.Builder
	code = run(args, b.machine, &stdout, &stderr)
	for _, path := range b.kept {
		if _, err := os.Stat(path); err != nil {
			t.Errorf("a file that is no cache is gone: %v", err)
		}
	}
	return stdout.String() + stderr.String(), code
}

// files lists the files below dir, or nil when there is no such folder.
func files(dir string) []string {
	var names []string
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() {
			rel, _ := filepath.Rel(dir, path)
			names = append(names, filepath.ToSlash(rel))
		}
		return nil
	})
	return names
}

func whole(dir string) bool { return slices.Equal(files(dir), []string{"blob", "sub/blob"}) }

func exists(path string) bool {
	_, err := os.Lstat(path)
	return !errors.Is(err, fs.ErrNotExist)
}

func everySystem(t *testing.T, test func(t *testing.T, goos string)) {
	t.Helper()
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) { test(t, goos) })
	}
}

func TestAnIdleRunnerLetsCleanTakeEveryCache(t *testing.T) {
	everySystem(t, func(t *testing.T, goos string) {
		b := newBox(t, goos)
		out, code := b.run(t, "caches", "clean")
		if code != 0 || strings.Contains(out, "SKIP") {
			t.Errorf("exit %d\n%s", code, out)
		}
		for _, cache := range b.caches {
			if exists(cache) {
				t.Errorf("still there: %s", cache)
			}
			if exists(filepath.Join(filepath.Dir(cache), cleanup.Trash)) {
				t.Errorf("a trash is left next to %s", cache)
			}
		}
		if !slices.Contains(b.fakes.Ran, "mise prune --yes") {
			t.Errorf("mise did not prune: %q", b.fakes.Ran)
		}
	})
}

func TestAJobOrADoubtKeepsEverything(t *testing.T) {
	everySystem(t, func(t *testing.T, goos string) {
		for name, c := range map[string]struct {
			jobs map[string]fake.Answer
			says string
			code int
		}{
			"a job":   {busy, "SKIP: a runner job is executing", 0},
			"a doubt": {unknown, "SKIP: cannot tell", 2},
		} {
			b := newBox(t, goos)
			b.fakes.Jobs = func(int) fake.Answer { return c.jobs[goos] }
			out, code := b.run(t, "caches", "clean")
			if code != c.code || !strings.Contains(out, c.says) || strings.Contains(out, "reclaimed") {
				t.Errorf("%s: exit %d\n%s", name, code, out)
			}
			for _, cache := range b.caches {
				if !whole(cache) {
					t.Errorf("%s: %s now holds %q", name, cache, files(cache))
				}
			}
			if slices.Contains(b.fakes.Ran, "mise prune --yes") {
				t.Errorf("%s: mise pruned", name)
			}
		}
	})
}

// Two sweeps at once would take each other's trash for a leftover.
func TestASecondCleanDeletesNothingWhileOneRuns(t *testing.T) {
	everySystem(t, func(t *testing.T, goos string) {
		b := newBox(t, goos)
		release, err := folders.Lock(b.lock())
		if err != nil {
			t.Fatal(err)
		}
		out, code := b.run(t, "caches", "clean")
		if code != 0 || !strings.Contains(out, "SKIP: another clean is running") || strings.Contains(out, "reclaimed") {
			t.Errorf("exit %d\n%s", code, out)
		}
		for _, cache := range b.caches {
			if !whole(cache) {
				t.Errorf("%s now holds %q", cache, files(cache))
			}
		}
		if slices.Contains(b.fakes.Ran, "mise prune --yes") {
			t.Errorf("ran %q", b.fakes.Ran)
		}
		if out, code := b.run(t, "caches", "report"); code != 0 || !strings.Contains(out, "report only") {
			t.Errorf("a report waits for no clean: exit %d\n%s", code, out)
		}
		release()
		if out, code := b.run(t, "caches", "clean"); code != 0 || exists(b.caches[0]) {
			t.Errorf("after the other clean: exit %d\n%s", code, out)
		}
	})
}

func TestALockThatCannotBeTakenDeletesNothing(t *testing.T) {
	b := newBox(t, "linux")
	if err := os.Mkdir(b.lock(), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, code := b.run(t, "caches", "clean"); code != 2 || !strings.Contains(out, "SKIP: cannot take the lock") || !whole(b.caches[0]) {
		t.Errorf("exit %d\n%s", code, out)
	}
}

// A job may start before any check. Wherever it starts, no folder is ever half
// deleted, and none that the job could have opened loses its content: it is in
// its place, or whole in the trash when the job made its own one meanwhile.
func TestAJobThatStartsAtAnyMomentFindsNoTornFolder(t *testing.T) {
	everySystem(t, func(t *testing.T, goos string) {
		// One check for the report, one before mise, and two each for the module
		// cache, the build cache and two of the listed caches.
		idleRun := newBoxWith(t, goos, 2)
		idleRun.run(t, "caches", "clean")
		last := idleRun.fakes.Checks
		if last != 10 {
			t.Fatalf("%d checks", last)
		}
		for start := 2; start <= last; start++ {
			for name, jobs := range map[string]map[string]fake.Answer{"a job": busy, "a doubt": unknown} {
				for _, again := range []bool{false, true} {
					t.Run(fmt.Sprintf("%s from check %d, made again %v", name, start, again), func(t *testing.T) {
						b := newBoxWith(t, goos, 2)
						var remade []string
						b.fakes.Jobs = func(check int) fake.Answer {
							if check < start {
								return idle[goos]
							}
							for _, cache := range b.caches {
								if again && check == start && inTrash(cache) != "" {
									put(t, filepath.Join(cache, "new"))
									remade = append(remade, cache)
								}
							}
							return jobs[goos]
						}
						out, code := b.run(t, "caches", "clean")
						if want := map[string]int{"a job": 0, "a doubt": 2}[name]; code != want || !strings.Contains(out, "SKIP: ") {
							t.Errorf("exit %d, want %d\n%s", code, want, out)
						}
						if b.fakes.Checks != start {
							t.Errorf("%d checks: the sweep went on after check %d", b.fakes.Checks, start)
						}
						gone := 0
						for _, cache := range b.caches {
							switch old := inTrash(cache); {
							case slices.Contains(remade, cache):
								if !whole(old) || !slices.Equal(files(cache), []string{"new"}) {
									t.Errorf("made again: %s holds %q, the trash %q", cache, files(cache), files(old))
								}
							case !exists(cache) && old == "":
								gone++
							case !whole(cache) || old != "":
								t.Errorf("torn: %s holds %q, the trash %q", cache, files(cache), old)
							}
						}
						// The build cache is two folders, and goes with checks 5 and 6.
						if want := map[int]int{5: 1, 6: 1, 7: 3, 8: 3, 9: 4, 10: 4}[start]; gone != want {
							t.Errorf("%d folders are gone before check %d, want %d", gone, start, want)
						}
					})
				}
			}
		}
	})
}

// inTrash is where a retired folder lies now, or "".
func inTrash(cache string) string {
	found, _ := filepath.Glob(filepath.Join(filepath.Dir(cache), cleanup.Trash, "*", filepath.Base(cache)))
	if len(found) == 0 {
		return ""
	}
	return found[0]
}

func TestWhatAnInterruptedCleanLeftGoesWithTheNextOneThatFindsNoJob(t *testing.T) {
	everySystem(t, func(t *testing.T, goos string) {
		b := newBox(t, goos)
		cache := b.caches[len(b.caches)-1]
		tree, err := folders.Open(filepath.Dir(cache))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tree.Retire([]string{filepath.Base(cache)}); err != nil {
			t.Fatal(err)
		}
		tree.Close()
		b.fakes.Jobs = func(int) fake.Answer { return busy[goos] }
		b.run(t, "caches", "clean")
		if !whole(inTrash(cache)) {
			t.Error("the leftover did not wait for the job")
		}
		b.fakes.Jobs = func(int) fake.Answer { return idle[goos] }
		out, code := b.run(t, "caches", "clean")
		if trash := filepath.Join(filepath.Dir(cache), cleanup.Trash); code != 0 || exists(trash) || !strings.Contains(out, "  cleared: "+trash+"\n") {
			t.Errorf("the leftover is still there, or nobody said so, exit %d\n%s", code, out)
		}
	})
}

// Tens of GB can wait there. A person who looks for them must see them, and
// the next clean must not need the knob of the one that was interrupted.
func TestEveryTrashIsReportedAndCleared(t *testing.T) {
	everySystem(t, func(t *testing.T, goos string) {
		b := newBox(t, goos)
		var trashes []string
		for _, cache := range append(b.caches, filepath.Join(b.home, ".cache", "huggingface")) {
			if trash := filepath.Join(filepath.Dir(cache), cleanup.Trash); !slices.Contains(trashes, trash) {
				trashes = append(trashes, trash)
				put(t, filepath.Join(trash, "0", "left", "x"))
			}
		}
		out, _ := b.run(t, "caches", "report")
		for _, trash := range trashes {
			if line := cleanup.TrashLine(trash, folders.Measure(trash)); len(line) != 1 || strings.Count(out, line[0]+"\n") != 1 {
				t.Errorf("not once in the report: %q\n%s", line, out)
			}
		}
		out, _ = b.run(t, "caches", "clean")
		for _, trash := range trashes {
			if exists(trash) || !strings.Contains(out, "  cleared: "+trash+"\n") {
				t.Errorf("not cleared: %s\n%s", trash, out)
			}
		}
		if out, _ = b.run(t, "caches", "report"); strings.Contains(out, cleanup.Trash) {
			t.Errorf("reports a trash that is gone\n%s", out)
		}
	})
}

func TestReportOnlyMeasures(t *testing.T) {
	everySystem(t, func(t *testing.T, goos string) {
		for word, jobs := range map[string]map[string]fake.Answer{"busy": busy, "idle": idle, "unknown": unknown} {
			b := newBox(t, goos)
			b.fakes.Jobs = func(int) fake.Answer { return jobs[goos] }
			bun, models := filepath.Join(b.home, ".bun", "install", "cache"), filepath.Join(b.home, ".cache", "huggingface")
			out, code := b.run(t, "caches", "report")
			for _, want := range []string{
				"runner job: " + word,
				cleanup.CacheLine(bun, folders.Measure(bun))[0] + "\n",
				cleanup.ModelCacheLine(models, folders.Measure(models)) + "\n",
				" org/name ",
				"3.0G free of 9.0G",
				"report only",
			} {
				if !strings.Contains(out, want) {
					t.Errorf("%s: no %q in\n%s", word, want, out)
				}
			}
			if code != 0 || !slices.Equal(b.fakes.Ran, []string{"go env GOMODCACHE GOCACHE"}) {
				t.Errorf("%s: exit %d, ran %q", word, code, b.fakes.Ran)
			}
			for _, cache := range b.caches {
				if !whole(cache) {
					t.Errorf("%s: the report changed %s", word, cache)
				}
			}
		}
	})
}

func TestModelsAreDeletedOnlyWhenAskedFor(t *testing.T) {
	everySystem(t, func(t *testing.T, goos string) {
		b := newBox(t, goos)
		b.env["DISK_GC_HUGGINGFACE"] = "1"
		b.kept = nil
		if out, code := b.run(t, "caches", "clean"); code != 0 || exists(filepath.Join(b.home, ".cache", "huggingface")) {
			t.Errorf("exit %d\n%s", code, out)
		}
	})
}

func TestAProgramThatIsMissingOrFailsStopsNothing(t *testing.T) {
	everySystem(t, func(t *testing.T, goos string) {
		for name, c := range map[string]struct {
			answers map[string]fake.Answer
			says    string
		}{
			"neither installed": {nil, ""},
			"both fail": {
				map[string]fake.Answer{"mise prune --yes": {Code: 1}, "go env GOMODCACHE GOCACHE": {Code: 1}},
				"mise: prune failed (non-fatal)\n  go: does not say where its caches are (non-fatal)",
			},
			"go names no absolute path": {
				map[string]fake.Answer{"go env GOMODCACHE GOCACHE": {Out: "go/pkg/mod\n.\n"}},
				"go: does not say where its caches are (non-fatal)",
			},
			"go keeps no build cache": {
				map[string]fake.Answer{"go env GOMODCACHE GOCACHE": {Out: filepath.Join(t.TempDir(), "mod") + "\noff\n"}}, "",
			},
		} {
			b := newBox(t, goos)
			b.fakes.Answers = c.answers
			out, code := b.run(t, "caches", "clean")
			if code != 0 || !strings.Contains(out, c.says) || !strings.Contains(out, "reclaimed") {
				t.Errorf("%s: exit %d\n%s", name, code, out)
			}
			if c.says == "" && strings.Contains(out, "non-fatal") {
				t.Errorf("%s: complains\n%s", name, out)
			}
			if exists(b.caches[len(b.caches)-1]) {
				t.Errorf("%s: the other caches are still there", name)
			}
			if !whole(b.caches[0]) || !whole(b.caches[1]) {
				t.Errorf("%s: Go's caches were deleted", name)
			}
		}
	})
}

func TestTheLinuxSideOfWindowsRunsFirstAsTheRunnersUser(t *testing.T) {
	// Without -u, wsl.exe runs as the distro's default user, whose caches these are.
	line := func(distro, models, mode string) string {
		return "wsl.exe -d " + distro +
			` -e bash -lc export DISK_GC_HUGGINGFACE="$2"; exec "$(wslpath -u "$0")" caches "$1" C:/repo/output/disk-gc/disk-gc-linux ` + mode + " " + models
	}
	for name, c := range map[string]struct {
		env  map[string]string
		line string
		code int
	}{
		"the defaults":     {nil, line("Ubuntu", "0", "report"), 0},
		"each knob":        {map[string]string{"RUNNER_GC_WSL_DISTRO": "other", "DISK_GC_HUGGINGFACE": "1"}, line("other", "1", "report"), 0},
		"a leg that fails": {nil, line("Ubuntu", "0", "report"), 2},
	} {
		b := newBox(t, "windows")
		b.env = c.env
		b.fakes.Answers[c.line] = fake.Answer{Out: "from the distro\n", Code: c.code}
		out, code := b.run(t, "caches", "report")
		if code != 0 || strings.Contains(out, "WSL leg failed") != (c.code != 0) {
			t.Errorf("%s: exit %d\n%s", name, code, out)
		}
		if linux, windows := strings.Index(out, "from the distro"), strings.Index(out, "host cache report"); linux < 0 || windows < linux {
			t.Errorf("%s: ran %q\n%s", name, b.fakes.Ran, out)
		}
	}
	for name, change := range map[string]func(*box){
		"turned off":   func(b *box) { b.env["DISK_GC_NO_WSL"] = "1" },
		"no wsl.exe":   func(b *box) { delete(b.fakes.Answers, "wsl.exe") },
		"not on Linux": func(b *box) { b.goos, b.fakes.JobQuestion = "linux", "pgrep -ax Runner.Worker" },
	} {
		b := newBox(t, "windows")
		b.env = map[string]string{}
		b.fakes.Answers["wsl.exe"] = fake.Answer{}
		change(b)
		if out, code := b.run(t, "caches", "clean"); code != 0 || strings.Contains(out, "WSL") {
			t.Errorf("%s: exit %d\n%s", name, code, out)
		}
	}
}

// A login shell reads the profile of the distro after it started. A model that
// nobody asked to delete takes hours to fetch again.
func TestAProfileOfTheDistroDoesNotAskForTheModels(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs the bash of a Linux or macOS")
	}
	home := t.TempDir()
	profile := "export DISK_GC_HUGGINGFACE=1\nwslpath() { printf '%s' \"$2\"; }\n"
	if err := os.WriteFile(filepath.Join(home, ".bash_profile"), []byte(profile), 0o644); err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(home, "disk-gc-linux")
	if err := os.WriteFile(program, []byte("#!/bin/sh\necho \"$DISK_GC_HUGGINGFACE $*\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for asked, want := range map[string]string{"": "0 caches clean\n", "1": "1 caches clean\n"} {
		args := cleanup.Host{HuggingFace: asked}.WSLArgs(program, "clean")
		inDistro := args[slices.Index(args, "-e")+1:]
		cmd := exec.Command(inDistro[0], inDistro[1:]...)
		cmd.Env = append(os.Environ(), "HOME="+home)
		if out, err := cmd.Output(); err != nil || string(out) != want {
			t.Errorf("asked %q: the distro ran with %q, error %v", asked, out, err)
		}
	}
}

func TestACallThatIsWrongDeletesNothing(t *testing.T) {
	for _, args := range [][]string{nil, {"caches"}, {"clean"}, {"caches", "clena"}, {"caches", "clean", "now"}, {"runners"}} {
		b := newBox(t, "linux")
		if out, code := b.run(t, args...); code != 2 || !strings.Contains(out, "usage: disk-gc caches report|clean") || !whole(b.caches[0]) {
			t.Errorf("%q: exit %d\n%s", args, code, out)
		}
	}
	b := newBox(t, "linux")
	b.home = ""
	if out, code := b.run(t, "caches", "clean"); code != 2 || b.fakes.Checks != 0 {
		t.Errorf("without a home folder: exit %d\n%s", code, out)
	}
}

// A non-interactive shell has no mise on its PATH, and the WSL side gets one.
func TestTheToolsOfMiseAreFoundWithoutAProfile(t *testing.T) {
	home := t.TempDir()
	if got := searchPath(home, "/usr/bin"); got != "/usr/bin" {
		t.Errorf("without shims: %q", got)
	}
	shims := filepath.Join(home, ".local", "share", "mise", "shims")
	put(t, filepath.Join(shims, "go"))
	if got, want := searchPath(home, "/usr/bin"), shims+string(os.PathListSeparator)+"/usr/bin"; got != want {
		t.Errorf("%q, want %q", got, want)
	}
}

// TestHangs is the program past its limit for the next test. Windows gives a
// program that was stopped the exit code 1, which pgrep means as "no job".
func TestHangs(t *testing.T) {
	if os.Getenv("DISK_GC_TEST_HANGS") == "" {
		t.Skip("only as a child of the next test")
	}
	time.Sleep(time.Minute)
}

// The real adapter, on a program that every system of this repo has.
func TestAProgramThatDoesNotRunIsNoAnswer(t *testing.T) {
	var system installed
	if out, problem, code := system.Output(time.Minute, "git", "--version"); code != 0 || !strings.HasPrefix(out, "git version") || problem != "" {
		t.Errorf("git: %q, complained %q, exit %d", out, problem, code)
	}
	// What a program complains about is the only trace of why it refused.
	if _, problem, code := system.Output(time.Minute, "git", "no-such-command"); code != 1 || !strings.Contains(problem, "no-such-command") {
		t.Errorf("a failing program: complained %q, exit %d", problem, code)
	}
	if _, _, code := system.Output(time.Minute, "no-such-program"); code != -1 {
		t.Errorf("a missing program: exit %d", code)
	}
	t.Setenv("DISK_GC_TEST_HANGS", "1")
	if _, _, code := system.Output(500*time.Millisecond, os.Args[0], "-test.run=^TestHangs$"); code != -1 {
		t.Errorf("a program past its limit: exit %d", code)
	}
	var shown strings.Builder
	if code := system.Show(&shown, "git", "--version"); code != 0 || !strings.HasPrefix(shown.String(), "git version") {
		t.Errorf("shown: %q, exit %d", shown.String(), code)
	}
	if !system.Has("git") || system.Has("no-such-program") {
		t.Error("Has")
	}
	if free, total, err := diskFree(t.TempDir()); err != nil || free == 0 || total < free {
		t.Errorf("free %d of %d, error %v", free, total, err)
	}
}
