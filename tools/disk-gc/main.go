// Command disk-gc reports the dev caches of this machine, which tools fill
// again on demand, and deletes them while no runner job is running: a job on
// the same machine builds from them (docs/runbook/runner-disk-gc.md).
//
//	disk-gc caches report   measure only
//	disk-gc caches clean    delete them
//
// On Windows it first does the same in the WSL distro. Exit 0 also stands for
// "a job, or another clean, is running, so nothing more was deleted"; 2 for a
// wrong call, or when nobody can tell whether one is running.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/folders"
)

// programs runs what is installed on this machine. The exit code is -1 when a
// program did not run, or did not end in time.
type programs interface {
	Has(name string) bool
	Output(limit time.Duration, name string, args ...string) (out string, code int)
	// Show lets the program print to w while it runs.
	Show(w io.Writer, name string, args ...string) (code int)
}

type installed struct{}

func (installed) Has(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

func (installed) Output(limit time.Duration, name string, args ...string) (out string, code int) {
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	var text strings.Builder
	// Audited: this program writes every name and argument itself; no shell.
	// nosemgrep: dangerous-exec-command, go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	cmd := exec.CommandContext(ctx, name, args...) //nolint:gosec // G204: audited above
	cmd.Stdout = &text
	cmd.WaitDelay = time.Second
	code = exitCode(cmd.Run())
	if ctx.Err() != nil {
		code = -1 // stopped at the limit; Windows would report the exit code 1
	}
	return text.String(), code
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
	free  func(path string) (free, total uint64, err error)
}

// lock is the file that one clean of this user holds at a time.
func (m machine) lock() string {
	return filepath.Join(m.home, ".cache", "dotfiles-disk-gc.lock")
}

func main() {
	home, _ := os.UserHomeDir() // run refuses to work without it
	self, _ := os.Executable()  // then the WSL side fails, and says so
	_ = os.Setenv("PATH", searchPath(home, os.Getenv("PATH")))
	os.Exit(run(os.Args[1:], machine{
		programs: installed{}, goos: runtime.GOOS, home: home, localAppData: os.Getenv("LOCALAPPDATA"),
		linux: filepath.Join(filepath.Dir(self), "disk-gc-linux"), env: os.Getenv, free: diskFree,
	}, os.Stdout, os.Stderr))
}

// searchPath puts mise's tools first. The shell that wsl.exe starts does not
// have them, and a clean without go would leave its two large caches.
func searchPath(home, path string) string {
	shims := filepath.Join(home, ".local", "share", "mise", "shims")
	if _, err := os.Stat(shims); err != nil {
		return path
	}
	return shims + string(os.PathListSeparator) + path
}

func run(args []string, m machine, stdout, stderr io.Writer) int {
	mode, ok := cleanup.ReadMode(args)
	if !ok {
		fmt.Fprintln(stderr, "usage: disk-gc caches report|clean")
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
	out, code := s.Output(30*time.Second, question[0], question[1:]...)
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
		if _, code := s.Output(time.Hour, "mise", "prune", "--yes"); code == 0 {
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
	return true
}

// cleanGo deletes what `go clean -modcache -cache` does. That command cannot
// look for a job between moving a folder and deleting it.
func (s *sweep) cleanGo() bool {
	out, _ := s.Output(time.Minute, "go", "env", "GOMODCACHE", "GOCACHE")
	modules, build := cleanup.GoCaches(out)
	if !filepath.IsAbs(modules) {
		s.say("  go: does not say where its caches are (non-fatal)")
		return true
	}
	if !s.collect("go module cache", filepath.Dir(modules), filepath.Base(modules)) {
		return false
	}
	if !filepath.IsAbs(build) {
		return true
	}
	names, _ := list(build) // a folder that is not there holds no cache
	return s.collect("go build cache", build, cleanup.GoBuildFolders(names)...)
}

// collect retires the folders of one parent and deletes them when a second
// check finds no job either. A job that started in between gets them back.
func (s *sweep) collect(label, parent string, names ...string) bool {
	if folders.HasTrash(parent) {
		if !s.mayGoOn(filepath.Join(parent, folders.Trash)) {
			return false
		}
		if err := folders.ClearTrash(parent); err != nil {
			s.say("  not cleared: %v", err)
		}
	}
	if !folders.Any(parent, names) {
		return true
	}
	if !s.mayGoOn(label) {
		return false
	}
	retired, err := folders.Retire(parent, names)
	if err != nil {
		s.say("  skipped (in use, or a link): %s: %v", label, err)
	}
	if len(retired.Moved()) == 0 {
		return true
	}
	if !s.mayGoOn(label) {
		for _, name := range retired.PutBack() {
			s.say("  %s was made again; the old one waits in %s for the next clean", filepath.Join(parent, name), folders.Trash)
		}
		return false
	}
	if err := retired.Delete(); err != nil {
		s.say("  not all deleted, the next clean goes on: %s: %v", label, err)
		return true
	}
	s.say("  removed: %s", label)
	return true
}
