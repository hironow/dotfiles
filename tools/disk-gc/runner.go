package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sync"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/folders"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
)

// stamp is the file in a workspace that says when a job last used it. The time
// of the folder itself does not change when a build writes further below.
const stamp = ".runner-gc-last-used"

// systemLimit is the time that a program of the system gets.
const systemLimit = 10 * time.Minute

// runnerSweep is one sweep of the runners of this machine.
type runnerSweep struct {
	machine
	settings runner.Settings
	out      io.Writer
	now      time.Time
	timeOver sync.Once // to say it once
}

func (s *runnerSweep) say(format string, args ...any) {
	fmt.Fprintf(s.out, "[runner-gc] %s %s\n", time.Now().Format(time.RFC3339), fmt.Sprintf(format, args...))
}

func runRunner(args []string, m machine, out io.Writer) int {
	env := map[string]string{}
	for _, name := range runner.Variables() {
		env[name] = m.env(name)
	}
	s := runnerSweep{machine: m, out: out, now: m.clock()}
	var mistake error
	s.settings, mistake = runner.ReadSettings(args, env, s.now)
	installs := s.installs()
	defer func() {
		for _, install := range installs {
			install.Close()
		}
	}()
	// The end of a job is a use, whatever stops this sweep.
	for _, install := range installs {
		s.stamp(install)
	}
	if mistake != nil {
		s.say("nothing deleted: %v", mistake)
		return s.settings.ExitCodeOfAMistake()
	}
	code := s.distroSide(env)
	if check := s.jobCheck(); s.settings.Skips(check) {
		s.say("SKIP: %s", check.Reason())
		return code
	}
	s.say("start (retention=%s) — %s : %s", s.settings.Retention, s.at(), s.disk())
	s.podman()
	if !s.settings.PodmanOnly {
		s.podmanOfOwners(installs)
		s.bunLitter()
		for _, install := range installs {
			s.sweep(install)
		}
		s.system()
	}
	s.say("done — %s : %s", s.at(), s.disk())
	return code
}

// distroSide sweeps the runner in the WSL distro first, where a system that
// has one keeps a second runner. Its failure does not stop this side.
func (s *runnerSweep) distroSide(env map[string]string) int {
	if !s.settings.SweepsTheDistro(s.goos) {
		return 0
	}
	distro := cleanup.Host{WSLDistro: s.env("RUNNER_GC_WSL_DISTRO")}.Distro()
	s.say("WSL distro '%s'", distro)
	if failed := s.Show(s.out, "wsl.exe", runner.LinuxArgs(distro, s.linux, env)...); failed != 0 {
		s.say("the sweep of the WSL distro failed (exit %d); going on with this side", failed)
		return 1
	}
	return 0
}

// installs opens the folders of the runners that this user may sweep.
func (s *runnerSweep) installs() (installs []*folders.Tree) {
	paths := []string{s.settings.Install}
	if s.settings.Install == "" {
		paths = nil
		for _, pattern := range s.installsAt {
			found, _ := filepath.Glob(filepath.Join(pattern, runner.InstallMark(s.goos)))
			for _, file := range found {
				paths = append(paths, filepath.Dir(file))
			}
		}
	}
	for _, at := range paths {
		install, err := folders.Open(at)
		if err != nil {
			s.say("%s: left alone: %v", at, err)
			continue
		}
		if !runner.MaySweep(s.user, install.Owner()) {
			install.Close()
			continue
		}
		installs = append(installs, install)
	}
	return installs
}

// stamp dates the workspace of the job that ended.
func (s *runnerSweep) stamp(install *folders.Tree) {
	if s.settings.Finished == "" {
		return
	}
	work, err := install.Sub("_work")
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		s.say("workspaces: %s is not stamped: %v", s.settings.Finished, err)
		return
	}
	defer work.Close()
	if !work.Any([]string{s.settings.Finished}) {
		return
	}
	if err := work.Stamp(s.settings.Finished, stamp, s.now); err != nil {
		s.say("workspaces: %s is not stamped: %v", s.settings.Finished, err)
	}
}

func (s *runnerSweep) jobCheck() cleanup.JobCheck {
	return runner.Check(s.processes(s.programs), s.pid, s.settings.JobEnd)
}

// mayGoOn checks for a job. If the stage has to stop, it says so.
func (s *runnerSweep) mayGoOn(stage string) bool {
	check := s.jobCheck()
	if check.Stops() {
		s.say("%s: SKIP (%s)", stage, check.Reason())
	}
	return !check.Stops()
}

// inTime says whether one more deletion, or one more question to Podman, may
// start. It is asked before each one, and never during one: what has started is
// finished.
func (s *runnerSweep) inTime() bool {
	if !s.settings.OutOfTime(s.clock().Sub(s.now)) {
		return true
	}
	s.timeOver.Do(func() {
		s.say("out of time: after %s the end of a job starts no further deletion; the rest waits for the next sweep", runner.JobEndBudget)
	})
	return false
}

// at is the disk that this sweep frees.
func (s *runnerSweep) at() string { return runner.DiskPath(s.goos, filepath.ToSlash(s.home)) }

func (s *runnerSweep) disk() string {
	free, total, err := s.free(filepath.FromSlash(s.at()))
	if err != nil {
		return "unknown"
	}
	return fmt.Sprintf("%s free of %s", cleanup.Size(int64(free)), cleanup.Size(int64(total))) //nolint:gosec // G115: no disk holds 8 EiB
}

// sweep deletes what one runner no longer needs.
func (s *runnerSweep) sweep(install *folders.Tree) {
	if !s.settings.DryRun {
		release, err := install.Lock()
		if errors.Is(err, folders.ErrLocked) {
			s.say("%s: SKIP (another sweep is running)", install.Path())
			return
		}
		if err != nil {
			s.say("%s: left alone, cannot take the lock: %v", install.Path(), err)
			return
		}
		defer release()
	}
	s.say("%s", install.Path())
	guarded := steps{say: s.say, mayGoOn: s.mayGoOn}
	s.clearTrash(guarded, install)
	s.logs(install)
	current := []string{install.LinkedTo("bin"), install.LinkedTo("externals")}
	superseded, archives := runner.SupersededRunner(s.list(install, "."), current, s.now)
	s.remove(guarded, install, "runner", superseded)
	s.removeFiles(install, "runner", archives)

	work, err := install.Sub("_work")
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		s.say("_work: left alone: %v", err)
		return
	}
	defer work.Close()
	s.clearTrash(guarded, work)
	s.scratch(guarded, work)
	s.remove(guarded, work, "toolcache", s.supersededTools(work))
	s.remove(guarded, work, "runner", runner.StagedUpdate(s.list(work, "."), current, s.now))
	if s.settings.AllowBusy {
		guarded.mayGoOn = func(string) bool { return true }
	}
	s.remove(guarded, work, "workspaces", s.coldWorkspaces(install, work))
}

func (s *runnerSweep) clearTrash(steps steps, tree *folders.Tree) {
	if !tree.HasTrash() || !s.inTime() {
		return
	}
	if !s.settings.DryRun {
		steps.clearTrash(tree)
		return
	}
	trash := filepath.Join(tree.Path(), cleanup.Trash)
	s.say("DRY-RUN: would clear %s (%s)", trash, cleanup.Size(folders.Measure(trash).Bytes))
}

// remove deletes the folders of one stage, one after the other, or says what it
// would delete.
func (s *runnerSweep) remove(steps steps, tree *folders.Tree, stage string, names []string) {
	for _, name := range names {
		if !s.inTime() {
			return
		}
		size := cleanup.Size(folders.Measure(filepath.Join(tree.Path(), filepath.FromSlash(name))).Bytes)
		if s.settings.DryRun {
			s.say("DRY-RUN: %s: would remove %s (%s)", stage, name, size)
			continue
		}
		gone, goOn := steps.remove(tree, stage, []string{name})
		for _, name := range gone {
			s.say("%s: removed %s (%s)", stage, name, size)
		}
		if !goOn {
			return
		}
	}
}

// removeFiles deletes files that no job opens.
func (s *runnerSweep) removeFiles(tree *folders.Tree, stage string, names []string) {
	if len(names) == 0 || !s.inTime() {
		return
	}
	if s.settings.DryRun {
		s.say("DRY-RUN: %s: would remove %d file(s), such as %s", stage, len(names), names[0])
		return
	}
	removed, err := tree.RemoveFiles(names)
	if err != nil {
		s.say("%s: not all removed: %v", stage, err)
	}
	s.say("%s: removed %d file(s), such as %s", stage, len(removed), names[0])
}

func (s *runnerSweep) list(tree *folders.Tree, dir string) []runner.Entry {
	entries, err := tree.List(dir)
	if err != nil {
		s.say("%s: cannot be read: %v", filepath.Join(tree.Path(), dir), err)
	}
	return entries
}

// scratch deletes what a job that is over left among the temporary files. The
// runner makes that folder again for each job, and nothing else empties it.
func (s *runnerSweep) scratch(steps steps, work *folders.Tree) {
	at := runner.Scratch(s.goos)
	if at == "" {
		return
	}
	entries := s.list(work, at)
	var oldFolders, oldFiles []string
	for _, name := range runner.OldFolders(entries, s.now, s.settings.LogAge) {
		oldFolders = append(oldFolders, path.Join(at, name))
	}
	for _, name := range runner.OldLogs(entries, s.now, s.settings.LogAge) {
		oldFiles = append(oldFiles, path.Join(at, name))
	}
	s.remove(steps, work, "scratch", oldFolders)
	if len(oldFiles) > 0 && (s.settings.DryRun || s.mayGoOn("scratch")) {
		s.removeFiles(work, "scratch", oldFiles)
	}
}

// bunLitter deletes the programs that the setup of bun renamed aside because a
// process of this user held them open. Its own sweep runs only at the next
// install, so a machine where bun lives for hours keeps every one of them.
func (s *runnerSweep) bunLitter() {
	at := runner.BunLitter(s.goos, filepath.ToSlash(s.home))
	if at == "" {
		return
	}
	tree, err := folders.Open(filepath.FromSlash(at))
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	if err != nil {
		s.say("bun: left alone: %v", err)
		return
	}
	defer tree.Close()
	stale := runner.StaleBun(s.list(tree, "."), s.now)
	if len(stale) > 0 && (s.settings.DryRun || s.mayGoOn("bun")) {
		s.removeFiles(tree, "bun", stale)
	}
}

// logs deletes the old logs of the runner, which never does so itself.
func (s *runnerSweep) logs(install *folders.Tree) {
	logs, err := install.Files("_diag")
	if err != nil {
		s.say("_diag: cannot be read: %v", err)
	}
	s.removeFiles(install, "_diag", runner.OldLogs(logs, s.now, s.settings.LogAge))
}

// supersededTools looks into _tool/<tool>/<version>. The marker <arch>.complete
// is in the folder of the version, so only the whole of it may go.
func (s *runnerSweep) supersededTools(work *folders.Tree) (names []string) {
	for _, tool := range runner.Folders(s.list(work, "_tool")) {
		at := path.Join("_tool", tool)
		for _, version := range runner.SupersededVersions(runner.Folders(s.list(work, at)), s.settings.KeepSeries) {
			names = append(names, path.Join(at, version))
		}
	}
	return names
}

func (s *runnerSweep) coldWorkspaces(install, work *folders.Tree) []string {
	if !install.HasFile(".runner") {
		s.say("workspaces: %s has no .runner; left alone", install.Path())
		return nil
	}
	found := s.list(work, ".")
	for i, entry := range found {
		if entry.Kind != runner.Folder {
			continue
		}
		used, err := work.Changed(path.Join(entry.Name, stamp))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			s.say("workspaces: the last use of %s is unknown: %v", entry.Name, err)
		}
		found[i].Changed = used
	}
	inUse := []string{s.settings.Finished}
	for _, live := range s.settings.Live {
		inUse = append(inUse, work.Holding(live))
	}
	return runner.ColdWorkspaces(found, inUse, s.now, s.settings.Retention)
}

// system frees what belongs to no runner.
func (s *runnerSweep) system() {
	for _, command := range s.settings.SystemCommands(s.user) {
		if !s.Has(command[0]) {
			continue
		}
		if !s.inTime() {
			return
		}
		if s.settings.DryRun {
			s.say("DRY-RUN: would run %q", command)
			continue
		}
		result := "done"
		if _, _, code := s.Output(systemLimit, command[0], command[1:]...); code != 0 {
			result = fmt.Sprintf("failed with %d (non-fatal)", code)
		}
		s.say("%s: %s", command[0], result)
	}
}
