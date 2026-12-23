package cleanup

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestTheJobCheckReadsEachSystemsProcessList(t *testing.T) {
	const worker = `"Runner.Worker.exe","4242","Console","1","1,024 K"`
	for name, c := range map[string]struct {
		goos, out string
		code      int
		want      JobCheck
	}{
		"windows, a worker":                    {"windows", worker + "\r\n", 0, Busy},
		"windows, no worker, in any language":  {"windows", "情報: 指定された条件に一致するタスクは実行されていません。\r\n", 0, Idle},
		"windows, no worker, told on stderr":   {"windows", "", 0, Idle},
		"windows, tasklist failed":             {"windows", "", 1, Unknown},
		"windows, failed after a partial list": {"windows", worker, 1, Unknown},
		"windows, tasklist did not run":        {"windows", "", -1, Unknown},
		"linux, a worker":                      {"linux", "4242\n", 0, Busy},
		"linux, no worker":                     {"linux", "", 1, Idle},
		"linux, a syntax error of pgrep":       {"linux", "", 2, Unknown},
		"linux, a fatal error of pgrep":        {"linux", "", 3, Unknown},
		"linux, pgrep did not run":             {"linux", "", -1, Unknown},
		"darwin, no worker":                    {"darwin", "", 1, Idle},
	} {
		if got := (Host{GOOS: c.goos}).ReadJobCheck(c.out, c.code); got != c.want {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}

func TestTheJobCheckAsksForTheExactProcessName(t *testing.T) {
	// `pgrep -f` would match this program's own command line.
	// Without -a, pgrep of macOS leaves out its own ancestors, and so the job
	// that this program was started from.
	if got := strings.Join(Host{GOOS: "linux"}.JobQuestion(), "|"); got != "pgrep|-ax|Runner.Worker" {
		t.Error(got)
	}
	if got := strings.Join(Host{GOOS: "windows"}.JobQuestion(), "|"); got != "tasklist|/FI|IMAGENAME eq Runner.Worker.exe|/FO|CSV|/NH" {
		t.Error(got)
	}
}

func TestOnlyAnIdleRunnerLetsASweepGoOn(t *testing.T) {
	var unset JobCheck
	if Idle.Stops() || !Busy.Stops() || !Unknown.Stops() || !unset.Stops() {
		t.Errorf("stops: idle %v, busy %v, unknown %v, never filled in %v", Idle.Stops(), Busy.Stops(), Unknown.Stops(), unset.Stops())
	}
}

func TestAStopSaysWhyAndOnlyADoubtIsAnError(t *testing.T) {
	why, code := Busy.Stop("uv")
	if want := []string{
		"  SKIP: a runner job is executing (Runner.Worker alive); rerun when idle",
		"  (stopped before: uv)",
	}; !slices.Equal(why, want) || code != 0 {
		t.Errorf("busy: %q, exit %d", why, code)
	}
	why, code = Unknown.Stop("uv")
	if want := []string{
		"  SKIP: cannot tell whether a runner job is executing; nothing more deleted",
		"  (stopped before: uv)",
	}; !slices.Equal(why, want) || code != 2 {
		t.Errorf("unknown: %q, exit %d", why, code)
	}
	if got := Busy.Reason() + "; " + Unknown.Reason(); got != "a runner job is executing (Runner.Worker alive); cannot tell whether a runner job is executing" {
		t.Error(got)
	}
	if got := Idle.String() + " " + Busy.String() + " " + Unknown.String(); got != "idle busy unknown" {
		t.Error(got)
	}
}

func TestEachSystemHasItsOwnDevCaches(t *testing.T) {
	windows := Host{GOOS: "windows", Home: "C:/Users/me", LocalAppData: "C:/Users/me/AppData/Local"}
	if got, want := windows.DevCaches(), []string{
		"C:/Users/me/.bun/install/cache",
		"C:/Users/me/.cargo/registry/cache",
		"C:/Users/me/.cargo/registry/src",
		"C:/Users/me/AppData/Local/uv/cache",
		"C:/Users/me/AppData/Local/npm-cache",
	}; !slices.Equal(got, want) {
		t.Errorf("windows: %q", got)
	}
	linux := Host{GOOS: "linux", Home: "/home/me", LocalAppData: "/ignored"}
	if got, want := linux.DevCaches(), []string{
		"/home/me/.bun/install/cache",
		"/home/me/.cargo/registry/cache",
		"/home/me/.cargo/registry/src",
		"/home/me/.cache/uv",
		"/home/me/.npm/_cacache",
		"/home/me/.local/share/pnpm/store",
		"/home/me/.cache/ms-playwright",
		"/home/me/.cache/pip",
		"/home/me/.cache/node-gyp",
		"/home/me/.cache/dprint",
		"/home/me/.cache/golangci-lint",
	}; !slices.Equal(got, want) {
		t.Errorf("linux: %q", got)
	}
	windows.LocalAppData = ""
	if got := windows.DevCaches(); len(got) != 3 {
		t.Errorf("without LOCALAPPDATA: %q", got)
	}
}

// One model is tens of GB, and fetching it again is nothing like fetching a wheel.
func TestModelsAreCollectedOnlyWhenAskedForOnEverySystem(t *testing.T) {
	for _, goos := range []string{"windows", "linux"} {
		h := Host{GOOS: goos, Home: "/home/me", LocalAppData: "/home/me/local"}
		for _, no := range []string{"", "0"} {
			h.HuggingFace = no
			if got := h.DevCaches(); slices.Contains(got, h.Models()) {
				t.Errorf("%s: the models are collected with %q: %q", goos, no, got)
			}
		}
		h.HuggingFace = "1"
		if got := h.DevCaches(); !slices.Contains(got, "/home/me/.cache/huggingface") {
			t.Errorf("%s: the models were asked for and are not collected: %q", goos, got)
		}
	}
}

func TestGoNamesItsTwoCaches(t *testing.T) {
	for name, c := range map[string]struct{ out, modules, build string }{
		"both":              {"/home/me/go/pkg/mod\n/home/me/.cache/go-build\n", "/home/me/go/pkg/mod", "/home/me/.cache/go-build"},
		"windows":           {"C:\\Users\\me\\go\\pkg\\mod\r\nC:\\Users\\me\\AppData\\Local\\go-build\r\n", `C:\Users\me\go\pkg\mod`, `C:\Users\me\AppData\Local\go-build`},
		"build cache off":   {"/m\noff\n", "/m", ""},
		"no module cache":   {"\n/b\n", "", "/b"},
		"one line only":     {"/m\n", "", ""},
		"a warning as well": {"mise WARN x\n/m\n/b\n", "", ""},
		"nothing":           {"", "", ""},
	} {
		if modules, build := GoCaches(c.out); modules != c.modules || build != c.build {
			t.Errorf("%s: %q, %q", name, modules, build)
		}
	}
}

// `go clean -cache` deletes these folders and nothing else that is in GOCACHE.
func TestOnlyTheFoldersOfTheGoBuildCacheAreCollected(t *testing.T) {
	names := []string{"00", "9f", "ff", "0g", "FF", "a", "000", "README", "trim.txt", "_disk_gc_trash", ":0", "/a", "`a", "g0"}
	if got := GoBuildFolders(names); !slices.Equal(got, []string{"00", "9f", "ff"}) {
		t.Error(got)
	}
}

func TestALeftTrashIsReported(t *testing.T) {
	for name, c := range map[string]struct {
		found Folder
		want  []string
	}{
		"nothing left": {Folder{}, nil},
		"left":         {Folder{Place: Present, Bytes: 3 << 30}, []string{"  3.0G     /h/_disk_gc_trash (left by an interrupted clean; the next one deletes it)"}},
		"a link":       {Folder{Place: Linked}, []string{"  link     /h/_disk_gc_trash (clean leaves a link alone)"}},
	} {
		if got := TrashLine("/h/_disk_gc_trash", c.found); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q", name, got)
		}
	}
}

func TestEveryFolderThatCanHoldATrashIsNamedOnce(t *testing.T) {
	h := Host{GOOS: "windows", Home: "C:/h", LocalAppData: "C:/l"}
	want := []string{"C:/h/go/pkg", "C:/h/build", "C:/h/.bun/install", "C:/h/.cargo/registry", "C:/l/uv", "C:/l", "C:/h/.cache"}
	if got := h.Parents("C:/h/go/pkg/mod", "C:/h/build"); !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if got := h.Parents("", ""); !slices.Equal(got, want[2:]) {
		t.Errorf("without Go: %q", got)
	}
}

// wsl.exe starts a fresh environment, so the knob rides in the command line.
// Without -u it runs as the distro's default user, whose caches these are.
func TestTheLinuxSideGetsTheKnobOfThisRun(t *testing.T) {
	got := Host{HuggingFace: "1"}.WSLArgs("C:"+"\\"+"my repo"+"\\"+"disk-gc-linux", "clean")
	want := []string{
		"-d", "Ubuntu", "-e",
		"bash", "-lc", `export DISK_GC_HUGGINGFACE="$2"; exec "$(wslpath -u "$0")" caches "$1"`, "C:/my repo/disk-gc-linux", "clean", "1",
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	got = Host{WSLDistro: "other"}.WSLArgs("x", "report")
	if got[1] != "other" || !slices.Equal(got[6:], []string{"x", "report", "0"}) {
		t.Errorf("%q", got)
	}
}

func TestOnlyWindowsHasALinuxSide(t *testing.T) {
	for name, c := range map[string]struct {
		host Host
		want bool
	}{
		"windows":             {Host{GOOS: "windows"}, true},
		"windows, turned off": {Host{GOOS: "windows", NoWSL: "1"}, false},
		"windows, not off":    {Host{GOOS: "windows", NoWSL: "0"}, true},
		"linux":               {Host{GOOS: "linux"}, false},
	} {
		if got := c.host.HasLinuxSide(); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestACallNamesTheCachesAndWhatToDo(t *testing.T) {
	if mode, ok := ReadMode([]string{"caches", "report"}); !ok || mode != (Mode{Word: "report"}) {
		t.Errorf("report: %+v, %v", mode, ok)
	}
	if mode, ok := ReadMode([]string{"caches", "clean"}); !ok || mode != (Mode{Word: "clean", Clean: true}) {
		t.Errorf("clean: %+v, %v", mode, ok)
	}
	for _, args := range [][]string{nil, {"caches"}, {"clean"}, {"caches", ""}, {"caches", "clena"}, {"caches", "clean", "now"}, {"runner", "clean"}, {"runner", "report"}} {
		if mode, ok := ReadMode(args); ok || mode != (Mode{}) {
			t.Errorf("%q: %+v, %v", args, mode, ok)
		}
	}
}

func TestACacheThatIsALinkIsReportedAndLeftAlone(t *testing.T) {
	for name, c := range map[string]struct {
		found Folder
		line  []string
		moves bool
	}{
		"a folder": {Folder{Place: Present, Bytes: 2048}, []string{"  2.0K     /c"}, true},
		"a link":   {Folder{Place: Linked}, []string{"  link     /c (clean leaves a link alone)"}, false},
		"nothing":  {Folder{}, nil, false},
	} {
		if got := CacheLine("/c", c.found); !slices.Equal(got, c.line) {
			t.Errorf("%s: %q", name, got)
		}
		if got := c.found.Place.MayRetire(); got != c.moves {
			t.Errorf("%s: may retire %v", name, got)
		}
	}
}

func TestTheModelCacheSaysHowToDeleteItOrThatItIsALink(t *testing.T) {
	for name, c := range map[string]struct {
		found Folder
		line  string
	}{
		"a folder": {Folder{Place: Present, Bytes: 5 << 30}, "  5.0G     /m (opt-in: DISK_GC_HUGGINGFACE=1)"},
		"a link":   {Folder{Place: Linked}, "  link     /m (clean leaves a link alone)"},
	} {
		if got := ModelCacheLine("/m", c.found); got != c.line {
			t.Errorf("%s: %q", name, got)
		}
	}
}

// The expected values are what `du -h` prints for these sizes.
func TestSizesReadLikeDu(t *testing.T) {
	for size, want := range map[int64]string{
		0:                       "0",
		1:                       "1",
		1023:                    "1023",
		1024:                    "1.0K",
		1025:                    "1.1K",
		10 * 1024:               "10K",
		10*1024 - 1:             "10K",
		10*1024 + 1:             "11K",
		1023 * 1024:             "1023K",
		1024*1024 - 1:           "1.0M",
		44 * 1024 * 1024 * 1024: "44G",
		5 << 40:                 "5.0T",
		3000 << 40:              "3000T",
	} {
		if got := Size(size); got != want {
			t.Errorf("%d: %s, want %s", size, got, want)
		}
	}
}

func TestTheLargestModelsAreListedFirst(t *testing.T) {
	day := time.Date(2026, 11, 13, 12, 0, 0, 0, time.UTC)
	if got := ModelFolders([]string{"models--a--b", "datasets--a--b", ".locks", "version.txt"}); !slices.Equal(got, []string{"models--a--b"}) {
		t.Errorf("model folders: %q", got)
	}
	models := []Model{
		{Name: "models--org--small", Folder: Folder{Bytes: 1 << 20, Newest: day}},
		{Name: "models--org--name--with--dashes", Folder: Folder{Bytes: 77 << 30, Newest: day}},
		{Name: "models--org--empty"},
	}
	got := ModelLines(models)
	if want := []string{
		"    77G      org/name/with/dashes" + strings.Repeat(" ", 32) + " last file 2026-11-13",
		"    1.0M     org/small" + strings.Repeat(" ", 43) + " last file 2026-11-13",
		"    0        org/empty" + strings.Repeat(" ", 43) + " last file ?",
	}; !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	for range 12 {
		models = append(models, Model{Name: "models--x", Folder: Folder{Bytes: 5}})
	}
	if got := ModelLines(models); len(got) != 10 || !strings.Contains(got[0], "77G") {
		t.Errorf("%d lines, first %q", len(got), got[0])
	}
}
