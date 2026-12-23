// Package cleanup holds the decisions of the disk cleanup. The words are those
// of the provable glossary (glossary/): a job check, a sweep, a dev cache.
package cleanup

import (
	"cmp"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// JobCheck is the answer of one look at the processes: is a runner job
// running? The zero value is Unknown, so an answer that nobody filled in
// deletes nothing.
type JobCheck int

const (
	Unknown JobCheck = iota
	Idle
	Busy
)

func (c JobCheck) String() string {
	switch c {
	case Idle:
		return "idle"
	case Busy:
		return "busy"
	default:
		return "unknown"
	}
}

// JobQuestion is the command that lists the job's process on this system. On
// macOS, only -a lets pgrep name a process that this program was started from.
func (h Host) JobQuestion() []string {
	if h.GOOS == "windows" {
		return []string{"tasklist", "/FI", "IMAGENAME eq Runner.Worker.exe", "/FO", "CSV", "/NH"}
	}
	return []string{"pgrep", "-ax", "Runner.Worker"}
}

// ReadJobCheck reads what that command answered. tasklist says "no such task"
// in the language of the system, so only the name in its list counts.
func (h Host) ReadJobCheck(out string, code int) JobCheck {
	switch {
	case h.GOOS == "windows" && code != 0:
		return Unknown
	case h.GOOS == "windows" && strings.Contains(out, `"Runner.Worker.exe"`):
		return Busy
	case h.GOOS == "windows":
		return Idle
	case code == 0:
		return Busy
	case code == 1:
		return Idle
	default:
		return Unknown
	}
}

// Stops says whether a sweep must delete nothing more after this answer. A
// doubt counts as a job: a check that fails open deletes under one.
func (c JobCheck) Stops() bool { return c != Idle }

// Stop returns what a stopped sweep prints, and its exit code.
func (c JobCheck) Stop(before string) (lines []string, code int) {
	advice := "nothing more deleted"
	code = 2
	if c == Busy {
		advice = "rerun when idle"
		code = 0
	}
	return []string{"  SKIP: " + c.Reason() + "; " + advice, "  (stopped before: " + before + ")"}, code
}

// Reason says why a sweep stops.
func (c JobCheck) Reason() string {
	if c == Busy {
		return "a runner job is executing (Runner.Worker alive)"
	}
	return "cannot tell whether a runner job is executing"
}

// Host is a machine as a sweep of its dev caches sees it. Paths use "/". The
// knobs hold what the environment says; "1" turns one on.
type Host struct {
	GOOS               string
	Home, LocalAppData string
	// HuggingFace is DISK_GC_HUGGINGFACE: delete the models as well.
	HuggingFace string
	// NoWSL is DISK_GC_NO_WSL: leave the WSL distro alone.
	NoWSL string
	// WSLDistro is RUNNER_GC_WSL_DISTRO.
	WSLDistro string
}

// Mode is what a call asks for.
type Mode struct {
	Word  string
	Clean bool
}

// ReadMode reads the command line.
func ReadMode(args []string) (mode Mode, ok bool) {
	if len(args) != 2 || args[0] != "caches" || args[1] != "report" && args[1] != "clean" {
		return Mode{}, false
	}
	return Mode{Word: args[1], Clean: args[1] == "clean"}, true
}

// Trash is the folder, inside the parent of what is deleted and so on the same
// disk, that holds retired folders until they are gone.
const Trash = "_disk_gc_trash"

// Place tells what is at a path.
type Place int

const (
	// Missing also stands for a file: there is no folder.
	Missing Place = iota
	// Linked is a symbolic link, or a junction of Windows.
	Linked
	Present
)

// MayRetire says whether the sweep may move what is there. Neither a link nor
// its target is the sweep's to delete.
func (p Place) MayRetire() bool { return p == Present }

// Folder is what is at a path.
type Folder struct {
	Place Place
	// Bytes is the space that it takes on the disk.
	Bytes int64
	// Newest is when its newest file was written, zero without a file. It is
	// the closest thing to "last fetched".
	Newest time.Time
}

// CacheLine reports one cache, if there is one.
func CacheLine(path string, found Folder) []string {
	switch found.Place {
	case Present:
		return []string{fmt.Sprintf("  %-8s %s", Size(found.Bytes), path)}
	case Linked:
		return []string{fmt.Sprintf("  %-8s %s (clean leaves a link alone)", "link", path)}
	default:
		return nil
	}
}

// TrashLine reports what an interrupted clean left in a trash, if anything.
func TrashLine(path string, found Folder) []string {
	lines := CacheLine(path, found)
	if found.Place == Present {
		lines[0] += " (left by an interrupted clean; the next one deletes it)"
	}
	return lines
}

// Models is the cache of Hugging Face. One model is tens of GB.
func (h Host) Models() string {
	return path.Join(h.Home, ".cache/huggingface")
}

// DevCaches lists the folders that tools fill again on demand, in the order in
// which a sweep takes them. Go's two caches come from Go itself.
func (h Host) DevCaches() []string {
	caches := []string{
		path.Join(h.Home, ".bun/install/cache"),
		path.Join(h.Home, ".cargo/registry/cache"),
		path.Join(h.Home, ".cargo/registry/src"),
	}
	if h.GOOS != "windows" {
		for _, cache := range []string{
			".cache/uv", ".npm/_cacache", ".local/share/pnpm/store", ".cache/ms-playwright",
			".cache/pip", ".cache/node-gyp", ".cache/dprint", ".cache/golangci-lint",
		} {
			caches = append(caches, path.Join(h.Home, cache))
		}
	} else if h.LocalAppData != "" {
		caches = append(caches, path.Join(h.LocalAppData, "uv/cache"), path.Join(h.LocalAppData, "npm-cache"))
	}
	if h.HuggingFace == "1" {
		caches = append(caches, h.Models())
	}
	return caches
}

// Parents lists the folders that hold a cache, and so the trash of a clean. The
// models count even when this run leaves them: an earlier one may have been
// asked to delete them. A cache of Go that is not in use is "".
func (h Host) Parents(modules, build string) []string {
	var parents []string
	if modules != "" {
		parents = append(parents, path.Dir(modules))
	}
	if build != "" {
		parents = append(parents, build)
	}
	for _, cache := range append(h.DevCaches(), h.Models()) {
		if parent := path.Dir(cache); !slices.Contains(parents, parent) {
			parents = append(parents, parent)
		}
	}
	return parents
}

// HasLinuxSide says whether to do the same in the WSL distro, where most of
// the caches of a Windows machine are.
func (h Host) HasLinuxSide() bool {
	return h.GOOS == "windows" && h.NoWSL != "1"
}

// Distro is the WSL distro that has the runner.
func (h Host) Distro() string {
	return cmp.Or(h.WSLDistro, "Ubuntu")
}

// WSLArgs are the arguments of wsl.exe that run the Linux build of this
// program in the distro, as its default user. A login shell finds mise. The
// knob is set after the shell read its profile, so the profile cannot turn it on.
func (h Host) WSLArgs(binary, mode string) []string {
	return []string{
		"-d", h.Distro(), "-e",
		"bash", "-lc", `export DISK_GC_HUGGINGFACE="$2"; exec "$(wslpath -u "$0")" caches "$1"`,
		strings.ReplaceAll(binary, "\\", "/"), mode, cmp.Or(h.HuggingFace, "0"),
	}
}

// GoCaches reads what `go env GOMODCACHE GOCACHE` printed. A cache that is not
// in use is "".
func GoCaches(out string) (modules, build string) {
	lines := strings.Split(strings.ReplaceAll(out, "\r\n", "\n"), "\n")
	if len(lines) != 3 {
		return "", ""
	}
	modules, build = lines[0], lines[1]
	if build == "off" {
		build = ""
	}
	return modules, build
}

// GoBuildFolders picks the folders that hold the build cache, 00 to ff. A file
// that a person put next to them stays, as with `go clean -cache`.
func GoBuildFolders(names []string) []string {
	const digits = "0123456789abcdef"
	var folders []string
	for _, name := range names {
		if len(name) == 2 && strings.Trim(name, digits) == "" {
			folders = append(folders, name)
		}
	}
	return folders
}

// Size writes a number of bytes as `du -h` does: rounded up, with one decimal
// below 10.
func Size(bytes int64) string {
	if bytes < 1024 {
		return strconv.FormatInt(bytes, 10)
	}
	const units = "KMGT"
	unit, scale := 0, int64(1024)
	for unit+1 < len(units) && bytes > scale*1023 {
		unit++
		scale *= 1024
	}
	if tenths := roundUp(bytes, scale, 10); tenths < 100 {
		return fmt.Sprintf("%d.%d%c", tenths/10, tenths%10, units[unit])
	}
	return fmt.Sprintf("%d%c", roundUp(bytes, scale, 1), units[unit])
}

// roundUp is bytes*times/scale, rounded up, without an overflow.
func roundUp(bytes, scale, times int64) int64 {
	return bytes/scale*times + (bytes%scale*times+scale-1)/scale
}

// ModelCacheLine reports the cache of all models.
func ModelCacheLine(path string, found Folder) string {
	if found.Place == Linked {
		return CacheLine(path, found)[0]
	}
	return fmt.Sprintf("  %-8s %s (opt-in: DISK_GC_HUGGINGFACE=1)", Size(found.Bytes), path)
}

// Model is one model in the cache of Hugging Face. Name is its folder there.
type Model struct {
	Folder
	Name string
}

// ModelFolders picks the folders that hold a model.
func ModelFolders(names []string) []string {
	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return !strings.HasPrefix(name, "models--") })
}

// ModelLines reports the ten largest models. Which of them CI still needs
// cannot be read from a single total.
func ModelLines(models []Model) []string {
	largest := slices.Clone(models)
	slices.SortStableFunc(largest, func(a, b Model) int { return cmp.Compare(b.Bytes, a.Bytes) })
	var lines []string
	for _, m := range largest[:min(len(largest), 10)] {
		name := strings.ReplaceAll(strings.TrimPrefix(m.Name, "models--"), "--", "/")
		newest := "?"
		if !m.Newest.IsZero() {
			newest = m.Newest.Format(time.DateOnly)
		}
		lines = append(lines, fmt.Sprintf("    %-8s %-52s last file %s", Size(m.Bytes), name, newest))
	}
	return lines
}
