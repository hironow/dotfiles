// Command disk-gc frees disk space on a machine with a GitHub Actions runner,
// and only while no job is running (docs/runbook/runner-disk-gc.md).
//
//	disk-gc caches report   measure the dev caches, which tools fill again
//	disk-gc caches clean    delete them
//	disk-gc runner          delete what the runners of this machine left
//	disk-gc runner --job-end   the same, from the hook at the end of a job
//	disk-gc status          say whether the sweep of this machine happens
//
// On Windows a sweep of the whole machine does the same in the WSL distro
// first; the hook at the end of a job and a sweep held to one install stay on
// this side, because the distro sweeps itself on its own timer. Exit 0 also
// stands for
// "a job, or another sweep, is running, so nothing more was deleted"; 2 for a
// wrong call, or when a clean cannot tell whether a job is running. The knobs
// of the runner sweep are the RUNNER_GC_* variables of internal/runner.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/folders"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
)

// programs runs what is installed on this machine. The exit code is -1 when a
// program did not run, or did not end in time.
type programs interface {
	Has(name string) bool
	// Output returns what the program printed, and what it complained about
	// when it failed.
	Output(limit time.Duration, name string, args ...string) (out, problem string, code int)
	// Show lets the program print to w while it runs.
	Show(w io.Writer, name string, args ...string) (code int)
}

type installed struct{}

func (installed) Has(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func (installed) Output(limit time.Duration, name string, args ...string) (out, problem string, code int) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	var text, complaint strings.Builder
	// Audited: this program writes every name and argument itself; no shell.
	// nosemgrep: dangerous-exec-command, go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: audited above
	cmd.Stdout, cmd.Stderr = &text, &complaint
	cmd.WaitDelay = time.Second
	code = exitCode(cmd.Run())
	if ctx.Err() != nil {
		code = -1 // stopped at the limit; Windows would report the exit code 1
	}
	return text.String(), complaint.String(), code
}

func (installed) Show(w io.Writer, name string, args ...string) (code int) {
	// Audited: wsl.exe with the core's arguments. The distro comes from the
	// user's own environment, as one argument.
	// nosemgrep: dangerous-exec-command, go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	cmd := exec.Command(name, args...) //nolint:gosec // G204: audited above
	cmd.Stdout, cmd.Stderr = w, w
	return exitCode(cmd.Run())
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode()
	}
	return -1
}

// machine is where a sweep runs.
type machine struct {
	programs
	goos               string
	home, localAppData string
	// linux is the build of this program for the WSL distro.
	linux string
	env   func(name string) string
	clock func() time.Time
	free  func(path string) (free, total uint64, err error)

	// processes lists the processes of this machine, each system in its own
	// way.
	processes func(programs) runner.Snapshot

	// self is this program, and pid its process.
	self string
	pid  int
	// user is the ID of the user who runs it, -1 on Windows. lookUp finds
	// another one.
	user   int
	lookUp func(id int) (name, home string, err error)
	// installsAt are the patterns of the folders that hold a runner.
	installsAt []string
}

// lock is the file that one clean of this user holds at a time.
func (m machine) lock() string {
	return filepath.Join(m.home, ".cache", "dotfiles-disk-gc.lock")
}

func main() {
	home, _ := os.UserHomeDir() // run refuses to work without it
	self, _ := os.Executable()  // then the WSL side fails, and says so
	_ = os.Setenv("PATH", searchPath(home, os.Getenv("PATH")))
	built := filepath.Dir(self) // output/disk-gc of the checkout, on Windows
	os.Exit(run(os.Args[1:], machine{
		programs: installed{}, goos: runtime.GOOS, home: home, localAppData: os.Getenv("LOCALAPPDATA"),
		linux: filepath.Join(built, "disk-gc-linux"), env: os.Getenv, clock: time.Now, free: diskFree,
		processes: systemProcesses,
		self:      self, pid: os.Getpid(), user: os.Getuid(), lookUp: lookUp,
		installsAt: runner.InstallsAt(runtime.GOOS, filepath.ToSlash(home)),
	}, os.Stdout, os.Stderr))
}

func lookUp(id int) (name, home string, err error) {
	found, err := user.LookupId(strconv.Itoa(id))
	if err != nil {
		return "", "", err
	}
	return found.Username, found.HomeDir, nil
}

// searchPath puts mise's tools first. The shell that wsl.exe starts does not
// have them, and a clean without go would leave its two large caches.
func searchPath(home, path string) string {
	if home == "" {
		return path
	}
	shims := filepath.Join(home, ".local", "share", "mise", "shims")
	if _, err := os.Stat(shims); err != nil {
		return path
	}
	return shims + string(os.PathListSeparator) + path
}

func run(args []string, m machine, stdout, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "runner" {
		return runRunner(args[1:], m, stdout)
	}
	if len(args) > 0 && args[0] == "status" {
		return runStatus(args[1:], m, stdout)
	}
	mode, ok := cleanup.ReadMode(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: disk-gc caches report|clean, disk-gc runner [--job-end], or disk-gc status")
		return 2
	}
	if m.home == "" {
		fmt.Fprintln(stderr, "disk-gc: this user has no home folder")
		return 2
	}
	s := sweep{
		machine: m, out: stdout,
		host: cleanup.Host{
			GOOS: m.goos, Home: filepath.ToSlash(m.home), LocalAppData: filepath.ToSlash(m.localAppData),
			HuggingFace: m.env("DISK_GC_HUGGINGFACE"), NoWSL: m.env("DISK_GC_NO_WSL"), WSLDistro: m.env("RUNNER_GC_WSL_DISTRO"),
		},
	}
	s.linuxSide(mode.Word)
	s.report()
	if !mode.Clean {
		s.say("--- (report only; run with 'clean' to reclaim) ---")
		return 0
	}
	s.say("--- 🧹 reclaiming ---")
	release, err := folders.Lock(m.lock())
	if errors.Is(err, folders.ErrLocked) {
		s.say("  SKIP: another clean is running; nothing deleted")
		return 0
	}
	if err != nil {
		s.say("  SKIP: cannot take the lock, so another clean may be running; nothing deleted: %v", err)
		return 2
	}
	defer release()
	if s.clean() {
		s.say("--- ✅ host caches reclaimed ---")
	}
	return s.code
}

// sweep is one run on one machine.
type sweep struct {
	machine
	host cleanup.Host
	out  io.Writer
	code int
}

func (s *sweep) say(format string, args ...any) {
	fmt.Fprintf(s.out, format+"\n", args...)
}

// linuxSide does the same in the WSL distro, where most of the caches are. It
// has its own runner, so neither side stops the other.
func (s *sweep) linuxSide(mode string) {
	if !s.host.HasLinuxSide() || !s.Has("wsl.exe") {
		return
	}
	s.say("--- 🐧 WSL distro '%s' (runner user) ---", s.host.Distro())
	if s.Show(s.out, "wsl.exe", s.host.WSLArgs(s.linux, mode)...) != 0 {
		s.say("  (WSL leg failed; continuing with the Windows profile)")
	}
	s.say("")
}

func (s *sweep) report() {
	s.say("--- 💽 host cache report ---")
	for _, cache := range s.host.DevCaches() {
		path := filepath.FromSlash(cache)
		for _, line := range cleanup.CacheLine(path, folders.Measure(path)) {
			s.say("%s", line)
		}
	}
	s.reportModels(filepath.FromSlash(s.host.Models()))
	modules, build := s.goCaches()
	for _, parent := range s.host.Parents(modules, build) {
		trash := filepath.Join(filepath.FromSlash(parent), cleanup.Trash)
		for _, line := range cleanup.TrashLine(trash, folders.Measure(trash)) {
			s.say("%s", line)
		}
	}
	if free, total, err := s.free(s.home); err == nil {
		s.say("  disk: %s free of %s", cleanup.Size(int64(free)), cleanup.Size(int64(total))) //nolint:gosec // G115: no disk holds 8 EiB
	}
	s.say("  runner job: %s (clean deletes only while idle)", s.jobCheck())
}

// reportModels lists the models one by one: which of them CI still needs is a
// decision that a single total cannot answer.
func (s *sweep) reportModels(cache string) {
	hub := filepath.Join(cache, "hub")
	names, err := list(hub)
	if err != nil {
		return
	}
	var models []cleanup.Model
	for _, name := range cleanup.ModelFolders(names) {
		models = append(models, cleanup.Model{Name: name, Folder: folders.Measure(filepath.Join(hub, name))})
	}
	s.say("%s", cleanup.ModelCacheLine(cache, folders.Measure(cache)))
	for _, line := range cleanup.ModelLines(models) {
		s.say("%s", line)
	}
}

// list names what is in a folder.
func list(dir string) (names []string, err error) {
	entries, err := os.ReadDir(dir)
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names, err
}

func (s *sweep) jobCheck() cleanup.JobCheck {
	question := s.host.JobQuestion()
	out, _, code := s.Output(30*time.Second, question[0], question[1:]...)
	return s.host.ReadJobCheck(out, code)
}

// mayGoOn checks for a job. If the sweep has to stop, it says so.
func (s *sweep) mayGoOn(before string) bool {
	check := s.jobCheck()
	if !check.Stops() {
		return true
	}
	lines, code := check.Stop(before)
	s.say("%s", strings.Join(lines, "\n"))
	s.code = code
	return false
}

// clean deletes the caches one by one. It returns false when a job, or a
// doubt, stopped it.
func (s *sweep) clean() bool {
	if s.Has("mise") {
		if !s.mayGoOn("mise prune") {
			return false
		}
		// mise deletes by itself, so nothing can look a second time.
		if _, _, code := s.Output(time.Hour, "mise", "prune", "--yes"); code == 0 {
			s.say("  mise: pruned unreferenced versions")
		} else {
			s.say("  mise: prune failed (non-fatal)")
		}
	}
	if s.Has("go") && !s.cleanGo() {
		return false
	}
	for _, cache := range s.host.DevCaches() {
		path := filepath.FromSlash(cache)
		if !s.collect(path, filepath.Dir(path), filepath.Base(path)) {
			return false
		}
	}
	// A clean that was asked to delete the models may have been interrupted.
	return s.collect("models", filepath.Dir(filepath.FromSlash(s.host.Models())))
}

// goCaches says where the caches of Go are, with "/", or "" for one that is not
// in use.
func (s *sweep) goCaches() (modules, build string) {
	if !s.Has("go") {
		return "", ""
	}
	out, _, _ := s.Output(time.Minute, "go", "env", "GOMODCACHE", "GOCACHE")
	modules, build = cleanup.GoCaches(filepath.ToSlash(out))
	if !filepath.IsAbs(modules) {
		return "", ""
	}
	if !filepath.IsAbs(build) {
		build = ""
	}
	return modules, build
}

// cleanGo deletes what `go clean -modcache -cache` does. That command cannot
// look for a job between moving a folder and deleting it.
func (s *sweep) cleanGo() bool {
	modules, build := s.goCaches()
	if modules == "" {
		s.say("  go: does not say where its caches are (non-fatal)")
		return true
	}
	if !s.collect("go module cache", filepath.Dir(modules), filepath.Base(modules)) {
		return false
	}
	if build == "" {
		return true
	}
	build = filepath.FromSlash(build)
	names, _ := list(build) // a folder that is not there holds no cache
	return s.collect("go build cache", build, cleanup.GoBuildFolders(names)...)
}

// collect deletes folders of one parent. It returns false when a job, or a
// doubt, stopped it.
func (s *sweep) collect(label, parent string, names ...string) bool {
	tree, err := folders.Open(parent)
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	if err != nil {
		s.say("  skipped: %s: %v", label, err)
		return true
	}
	defer tree.Close()
	guarded := steps{say: func(format string, args ...any) { s.say("  "+format, args...) }, mayGoOn: s.mayGoOn}
	if !guarded.clearTrash(tree) {
		return false
	}
	gone, goOn := guarded.remove(tree, label, names)
	if len(gone) > 0 {
		s.say("  removed: %s", label)
	}
	return goOn
}
