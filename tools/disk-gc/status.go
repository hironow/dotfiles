package main

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/folders"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/status"
)

// askLimit is the time that one question to a program of this machine gets.
const askLimit = 2 * time.Minute

// taskNames are the scheduled tasks of Windows that this report judges: the
// hourly sweep, the one that starts the distro and holds it open, and the
// watchdog, which is only checked for the window it opens.
const (
	varTask      = "RUNNER_GC_TASK_NAME"
	varAutoTask  = "RUNNER_GC_AUTOSTART_TASK_NAME"
	sweepTask    = "dotfiles-runner-gc"
	autostart    = "dotfiles-wsl-autostart"
	watchdogTask = "dotfiles-runner-watchdog"
	// interactiveTask makes a listener outside the service deliberate.
	interactiveTask = "dotfiles-runner-interactive"
)

// report is one reading of this machine. It only reads.
type report struct {
	machine
	out io.Writer
}

func (r *report) say(format string, args ...any) {
	fmt.Fprintf(r.out, format+"\n", args...)
}

func (r *report) lines(lines []status.Line) {
	for _, line := range lines {
		r.say("%s", line)
	}
}

func (r *report) heading(format string, args ...any) {
	r.say("")
	r.say("── %s ──────────────────────────────", fmt.Sprintf(format, args...))
}

// readable drops the zero bytes of UTF-16 while a program prints through it.
// wsl.exe answers in UTF-16, and a terminal that gets those bytes shows every
// letter with a hole beside it.
type readable struct{ to io.Writer }

func (r readable) Write(p []byte) (int, error) {
	if _, err := r.to.Write(bytes.ReplaceAll(p, []byte{0}, nil)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// ask runs one program and returns what it wrote, with the zero bytes of
// UTF-16 removed: wsl.exe and schtasks both answer in it.
func (r *report) ask(name string, args ...string) (text string, code int) {
	out, _, code := r.Output(askLimit, name, args...)
	return strings.ReplaceAll(out, "\x00", ""), code
}

// runStatus says whether the sweep of this machine really happens.
func runStatus(args []string, m machine, out io.Writer) int {
	r := report{machine: m, out: out}
	own := slices.Contains(args, "--identities")
	if len(args) > 1 || len(args) == 1 && !own {
		fmt.Fprintln(out, "usage: disk-gc status [--identities]")
		return 2
	}
	if own {
		fmt.Fprint(out, status.Identities(r.locals()))
		return 0
	}
	r.say("🧹 disk-GC status")
	locals := r.sides()
	r.heading("GitHub (the server's view)")
	r.lines(r.github(locals))
	r.say("")
	r.say("Collect now: just runner-gc    Install/repair: just runner-gc-install")
	return 0
}

// sides reports every side of this machine and returns the runners to ask the
// server about. A machine with a distro has two of them.
func (r *report) sides() []status.Local {
	if !runner.HasDistro(r.goos) {
		r.heading("Linux leg")
		r.lines(r.linuxSide().Lines())
		return r.locals()
	}
	distro := cleanup.Host{WSLDistro: r.env("RUNNER_GC_WSL_DISTRO")}.Distro()
	// Asked before anything else: every question to the distro starts it, so
	// a later answer would always read "running".
	listed, _ := r.ask("wsl.exe", "--list", "--quiet", "--running")
	r.heading("Windows leg")
	r.lines(r.windows(distro, status.Running(listed, distro)).Lines())
	r.heading("WSL leg (distro '%s')", distro)
	locals := r.locals()
	if failed := r.Show(readable{r.out}, "wsl.exe", status.DistroArgs(distro, r.linux)...); failed != 0 {
		r.lines([]status.Line{status.Unreachable(distro)})
		return locals
	}
	answer, _ := r.ask("wsl.exe", status.DistroArgs(distro, r.linux, "--identities")...)
	return append(locals, status.ReadIdentities(answer)...)
}

// linux reads the side that systemd runs.
func (r *report) linuxSide() status.Linux {
	side := status.Linux{Installs: r.installs()}
	side.Timer, _ = r.ask("systemctl", "is-active", "runner-gc.timer")
	side.Timer = strings.TrimSpace(side.Timer)
	side.Enabled, _ = r.ask("systemctl", "is-enabled", "runner-gc.timer")
	side.Enabled = strings.TrimSpace(side.Enabled)
	timers, _ := r.ask("systemctl", "list-timers", "runner-gc.timer", "--no-pager", "--no-legend")
	side.Schedule = strings.TrimSpace(timers)
	side.Result, _ = r.ask("systemctl", "show", "runner-gc.service", "-p", "Result", "--value")
	side.Result = strings.TrimSpace(side.Result)
	side.Journal, _ = r.ask("journalctl", "-u", "runner-gc.service", "--since", "-24 hours", "-o", "cat")
	for _, payload := range []string{"/usr/local/bin/disk-gc", "/usr/local/bin/runner-gc.sh"} {
		side.Payloads = append(side.Payloads, status.Payload{Path: payload, Runnable: runnable(payload)})
	}
	side.Legacy = runnable("/usr/local/bin/runner-gc")
	side.System, _ = r.ask("systemctl", "is-system-running")
	side.System = strings.TrimSpace(side.System)
	units, _ := r.ask("systemctl", "list-units", "--type=service", "--all", "--no-legend", "--plain", "actions.runner.*")
	side.Units = status.CountLines(units)
	side.Listeners = status.Listeners(r.names())
	// The pattern is bracketed so that it cannot match the question itself.
	keepalive, _ := r.ask("pgrep", "-fc", "dotfiles-wsl-keepaliv[e]")
	side.Keepalive = status.ReadCount(keepalive)
	disk, _ := r.ask("df", "-h", "/")
	side.Disk = status.ReadDisk(disk)
	return side
}

// windows reads the side that Task Scheduler runs.
func (r *report) windows(distro string, running bool) status.Windows {
	side := status.Windows{
		Distro: distro, Running: running,
		Sweep:     r.task(cmp.Or(r.env(varTask), sweepTask)),
		Autostart: r.task(cmp.Or(r.env(varAutoTask), autostart)),
		Others:    []status.Task{r.task(watchdogTask)},
		Disk:      r.diskLine(),
	}
	_, code := r.ask("schtasks", "/query", "/tn", interactiveTask)
	listeners := status.Listeners(r.names())
	for _, install := range r.installs() {
		found := status.Runner{
			At: install.At, Hook: install.Hook, Rejected: install.Rejected, Since: install.Since,
			Listeners: listeners, Interactive: code == 0, Unread: install.Unread,
		}
		name, url, shut := r.identity(install.At)
		if shut != nil {
			found.Unread = append(found.Unread, *shut)
			side.Runners = append(side.Runners, found)
			continue
		}
		found.Configured = name != "" && url != ""
		found.Service = status.Service(name, url)
		state, _ := r.ask("sc", "query", found.Service)
		config, codeOfConfig := r.ask("sc", "qc", found.Service)
		found.Installed = codeOfConfig == 0
		found.State, found.StartType = status.ReadService(state, config)
		side.Runners = append(side.Runners, found)
	}
	return side
}

// task reads one scheduled task. Its shape comes from the XML, which no
// language changes; of the line of numbers only the result is read.
func (r *report) task(name string) status.Task {
	shape, code := r.ask("schtasks", "/query", "/tn", name, "/xml", "ONE")
	task := status.Task{Name: name, Registered: code == 0}
	task.Logon, task.Triggers, task.Execute = status.ReadTaskShape(shape)
	runs, _ := r.ask("schtasks", "/query", "/tn", name, "/fo", "CSV", "/v", "/nh")
	read := status.ReadTaskRun(runs)
	task.Ran, task.Result, task.Last, task.Next, task.State = read.Ran, read.Result, read.Last, read.Next, read.State
	return task
}

// folders are the runners of this side.
func (r *report) folders() (found []string) {
	for _, pattern := range r.installsAt {
		marks, _ := filepath.Glob(filepath.Join(pattern, runner.InstallMark(r.goos)))
		for _, mark := range marks {
			found = append(found, filepath.Dir(mark))
		}
	}
	return found
}

// installs reads what the logs of each runner say about the hook that this
// sweep is installed as. The logs of the jobs are read, so only the report
// asks for this.
func (r *report) installs() (found []status.Install) {
	for _, at := range r.folders() {
		one := status.Install{At: at}
		text, _, shut := read(filepath.Join(at, ".env"))
		if shut != nil {
			// Without the .env the hook is unknown, and the jobs prove
			// nothing about a hook that nobody read.
			found = append(found, status.Install{At: at, Unread: []status.Unread{*shut}})
			continue
		}
		one.Hook = status.ReadHook(text)
		one.Rejected, one.Since = r.jobs(at, one.Hook)
		found = append(found, one)
	}
	return found
}

// jobs counts the jobs that ran after the hook was last set, and those whose
// log carries the sentence with which the runner refused it.
func (r *report) jobs(at, hook string) (rejected, since int) {
	set, err := os.Stat(filepath.Join(at, ".env"))
	if err != nil {
		return 0, 0
	}
	tree, err := folders.Open(at)
	if err != nil {
		return 0, 0
	}
	defer tree.Close()
	logs, _ := tree.List("_diag")
	names := status.JobLogs(logs, set.ModTime())
	// One log at a time: a worker writes close to a megabyte, and a machine
	// keeps tens of them, so holding them all would cost the report its memory
	// for nothing.
	refusal := status.Rejection(hook)
	for _, name := range names {
		text, _, _ := read(filepath.Join(at, "_diag", name))
		if status.Refused(text, refusal) {
			rejected++
		}
	}
	return rejected, len(names)
}

// identity is the name under which one install registered, and who owns it.
// A .runner that is there and says neither is no proof that the runner was
// never configured, so it comes back as a file that was not read.
func (r *report) identity(at string) (name, url string, shut *status.Unread) {
	path := filepath.Join(at, ".runner")
	text, missing, shut := read(path)
	if missing || shut != nil {
		return "", "", shut
	}
	name, url, err := status.ReadIdentity(text)
	if err != nil {
		return "", "", &status.Unread{Path: path, Reason: err.Error()}
	}
	return name, url, nil
}

// locals are the runners of this side, for the side that asks the server.
func (r *report) locals() (locals []status.Local) {
	listeners := status.Listeners(r.names())
	for _, at := range r.folders() {
		name, url, _ := r.identity(at)
		if name == "" || url == "" {
			continue
		}
		locals = append(locals, status.Local{
			Name: name, URL: url, Up: listeners > 0, Restart: r.restart(name, url),
		})
	}
	return locals
}

// restart is what a reader of this side does when the server disagrees.
func (r *report) restart(name, url string) string {
	if runner.HasDistro(r.goos) {
		return "just runner-svc-restart (turned down with 'a job is executing'? giving up on a hung job needs just runner-svc-restart-force)"
	}
	return "systemctl restart " + status.Unit(name, url)
}

// github asks the server about the runners that the legs found. It never fails
// the report: a missing gh, or an error of the API, is a doubt.
func (r *report) github(locals []status.Local) []status.Line {
	if len(locals) == 0 {
		return []status.Line{status.NoLocal()}
	}
	if !r.Has("gh") {
		return []status.Line{status.NoGh()}
	}
	listings := map[string][]status.Seen{}
	failed := map[string]bool{}
	var lines []status.Line
	for _, local := range locals {
		scope := status.Scope(local.URL)
		if _, asked := listings[scope]; !asked {
			answer, code := r.ask("gh", status.Ask(local.URL)...)
			listings[scope] = status.ReadSeen(answer)
			failed[scope] = code != 0
			if failed[scope] {
				lines = append(lines, status.Unchecked(scope))
			}
		}
		if !failed[scope] {
			lines = append(lines, local.Verdict(listings[scope]))
		}
	}
	return lines
}

// names are the programs that this machine runs right now.
func (r *report) names() (names []string) {
	for _, process := range r.processes(r.programs).Processes {
		names = append(names, process.Name)
	}
	return names
}

// diskLine is how much room is left on the disk that the sweep frees.
func (r *report) diskLine() string {
	at := runner.DiskPath(r.goos, filepath.ToSlash(r.home))
	free, total, err := r.free(filepath.FromSlash(at))
	if err != nil {
		return "unknown"
	}
	return fmt.Sprintf("%s: %s free of %s", at, cleanup.Size(int64(free)), cleanup.Size(int64(total))) //nolint:gosec // G115: no disk holds 8 EiB
}

// read is what a file holds. Missing says that it was never written, whose
// absence carries its own meaning; shut says that it is there and that this
// user could not read it. A reader that mixes the two names the wrong cure.
func read(path string) (text string, missing bool, shut *status.Unread) {
	raw, err := os.ReadFile(path) //nolint:gosec // G304: the caller builds the path from the folder of an install
	switch {
	case err == nil:
		return string(raw), false, nil
	case errors.Is(err, fs.ErrNotExist):
		return "", true, nil
	}
	return "", false, &status.Unread{Path: path, Reason: because(err)}
}

// because is what the system said, without the path it already names.
func because(err error) string {
	var path *fs.PathError
	if errors.As(err, &path) {
		return path.Err.Error()
	}
	return err.Error()
}

// runnable says that a file is there and may be started.
func runnable(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode()&0o111 != 0
}
