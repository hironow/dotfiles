package status

import (
	"strings"
)

// Results that Task Scheduler reports for a task that is not simply over.
const (
	// stillRunning is 0x41301, SCHED_S_TASK_RUNNING.
	stillRunning = 267009
	// startRefused is 0x800710E0: Task Scheduler turned down a second start
	// while an instance is alive. For the task that holds the distro open
	// that is the defence working.
	startRefused = 2147946720
)

// hidden is the program through which every task of this repository starts. A
// task that starts a console program itself opens a window in the session of
// the owner on every run.
const hidden = `\run-hidden.exe`

// Task is what Windows answered about one scheduled task.
type Task struct {
	Name string
	// Registered says that Task Scheduler knows the task at all.
	Registered bool
	// State is what Task Scheduler calls the state of the task, in the
	// language of the machine. It is shown, never judged.
	State string
	// Logon is how the task signs in, which decides whether it fires while
	// nobody is signed in.
	Logon string
	// Triggers are the kinds of trigger of the task.
	Triggers []string
	// Execute is the program of the first action.
	Execute string
	// Unread is why the XML of a registered task could not be read. Then
	// Logon, Triggers and Execute are unknown, and nothing is claimed about
	// them.
	Unread string
	// Ran says that the task has run since it was registered; Result is what
	// it ended with, and Last and Next are the two times, as Windows wrote
	// them.
	Ran        bool
	Result     int
	Last, Next string
}

// Runner is what Windows answered about one native runner install.
type Runner struct {
	// At is the folder of the install.
	At string
	// Service is the name that the runner registers, and Configured says
	// that the install has a .runner file to take it from.
	Service    string
	Configured bool
	// Installed, State and StartType are what the service control manager
	// answered.
	Installed bool
	State     string
	StartType string
	// Listeners is the number of Runner.Listener processes of this machine.
	Listeners int
	// Interactive says that the logon task of the interactive mode is
	// registered, which makes a listener outside the service deliberate.
	Interactive bool
	// Hook is the value in the .env of the install, and Rejected and Since
	// count the logs of the jobs since it was last set.
	Hook            string
	Rejected, Since int
	// Unread are the files of this install that are there and could not be
	// read. While one of them is shut, nothing else about the install is
	// claimed.
	Unread []Unread
}

// Windows is what the Windows side of a machine answered about itself.
type Windows struct {
	// Distro is the name of the WSL distro, and Running says that it was up
	// before anything here asked it a question.
	Distro  string
	Running bool
	// Sweep is the hourly task, Autostart the one that starts the distro at
	// logon, and Others are the tasks that are only checked for a window.
	Sweep, Autostart Task
	Others           []Task
	Runners          []Runner
	// Disk is the free space of the disk that the sweep frees.
	Disk string
}

// Lines is the report of the Windows side.
func (w Windows) Lines() []Line {
	lines := []Line{w.distro()}
	lines = append(lines, w.sweepTask()...)
	lines = append(lines, w.autostartTask()...)
	for _, task := range append([]Task{w.Sweep, w.Autostart}, w.Others...) {
		if task.Unread != "" {
			lines = append(lines, doubt("%s: its settings could not be read (%s) — how it signs in, what starts it and whether it opens a window are unchecked", task.Name, task.Unread))
			continue
		}
		if window := startsAWindow(task); window != nil {
			lines = append(lines, *window)
		}
	}
	if len(w.Runners) == 0 {
		lines = append(lines, note("no native Windows runner is installed"))
	}
	for _, runner := range w.Runners {
		lines = append(lines, runner.lines()...)
	}
	return append(lines, note("disk: %s", w.Disk))
}

func (w Windows) distro() Line {
	if w.Running {
		return good("distro '%s': running", w.Distro)
	}
	return doubt("distro '%s': stopped — the autostart task fires at the next logon (start it now: wsl -d %s)", w.Distro, w.Distro)
}

// sweepTask judges the hourly sweep, which has to fire while nobody is signed
// in.
func (w Windows) sweepTask() []Line {
	if !w.Sweep.Registered {
		return []Line{broken("scheduled task '%s' is not registered (run: just runner-gc-install)", w.Sweep.Name)}
	}
	lines := []Line{good("scheduled task: %s", w.Sweep.State)}
	if w.Sweep.Unread == "" {
		lines = append(lines, w.Sweep.principal())
	}
	switch {
	case !w.Sweep.Ran:
		lines = append(lines, doubt("last run: never since it was registered"))
	case w.Sweep.Result == 0:
		lines = append(lines, good("last run: %s (result 0)", w.Sweep.Last))
	case w.Sweep.Result == stillRunning:
		lines = append(lines, good("last run: running now (result %d = still going)", stillRunning))
	default:
		lines = append(lines, broken("last run: %s (result %d)", w.Sweep.Last, w.Sweep.Result))
	}
	return append(lines, note("next run: %s", w.Sweep.Next))
}

func (t Task) principal() Line {
	switch t.Logon {
	case "S4U", "Password", "ServiceAccount":
		return good("principal: %s (fires while nobody is signed in)", t.Logon)
	}
	return doubt("principal: %s — fires only while that account is signed in", t.Logon)
}

// autostartTask judges the task that starts the distro and then holds it open.
// It is judged on the shape of its trigger: a task that fires at logon is
// interactive by design, and it stays running on purpose, so neither the
// principal nor a result of 0 says anything.
func (w Windows) autostartTask() []Line {
	if !w.Autostart.Registered {
		return []Line{broken("autostart task '%s' is not registered (run: just runner-gc-install)", w.Autostart.Name)}
	}
	var lines []Line
	switch {
	case w.Autostart.Unread != "":
	case hasLogonTrigger(w.Autostart.Triggers):
		lines = append(lines, good("autostart task: a logon trigger (%s)", w.Autostart.State))
	default:
		lines = append(lines, broken("autostart task: no logon trigger — run: just runner-gc-install"))
	}
	switch {
	case !w.Autostart.Ran, w.Autostart.Result == 0, w.Autostart.Result == stillRunning:
		return lines
	case w.Autostart.Result == startRefused && w.Running:
		return append(lines, good("autostart last run: a second start was turned down (0x800710E0) while the instance that holds the distro open runs"))
	}
	return append(lines, broken("autostart last run: %s (result %d)", w.Autostart.Last, w.Autostart.Result))
}

// logonTrigger is the element that Task Scheduler writes for a trigger that
// fires at logon.
const logonTrigger = "LogonTrigger"

func hasLogonTrigger(triggers []string) bool {
	for _, trigger := range triggers {
		if trigger == logonTrigger {
			return true
		}
	}
	return false
}

// startsAWindow says that a task opens a console window in the session of the
// owner on every run, because it starts its program itself.
func startsAWindow(task Task) *Line {
	if !task.Registered || strings.HasSuffix(strings.ToLower(task.Execute), strings.ToLower(hidden)) {
		return nil
	}
	line := doubt("%s: starts %s itself — a console window opens on every run (install it again from an elevated terminal: docs/runbook/windows-host.md)", task.Name, task.Execute)
	return &line
}

// lines judges one install: whether its runner is reachable at all, and
// whether its hook runs. The verdict is on the effect, because this machine
// moves between the service and an interactive run on purpose.
func (r Runner) lines() []Line {
	if shut := Unreadable(r.Unread); len(shut) > 0 {
		return shut
	}
	if !r.Configured {
		return []Line{doubt("no .runner in %s — the runner was never configured", r.At)}
	}
	lines := []Line{r.service()}
	lines = append(lines, Hook(r.At+`\.env`, r.Hook))
	if r.Hook == "" {
		return lines
	}
	return append(lines, HookProof(r.Rejected, r.Since))
}

func (r Runner) service() Line {
	switch {
	case r.Installed && r.State == "Running":
		return good("service: Running (StartType=%s)", r.StartType)
	case r.Listeners > 0 && r.Interactive:
		return good("interactive mode: the logon task and a listener outside the service (service %s)", r.startType())
	case r.Listeners > 0:
		return doubt("service: %s but Runner.Listener runs outside it (run.cmd mode?) — it stops at logoff", r.state())
	case !r.Installed:
		return broken("service '%s' is not installed and no listener runs (run: just runner-svc-install)", r.Service)
	case r.StartType == "Disabled":
		return broken("service: %s and StartType=Disabled — offline without a word (run: just runner-svc-install)", r.State)
	}
	return broken("service: %s (StartType=%s) and no listener — run: just runner-svc-install", r.State, r.StartType)
}

func (r Runner) state() string {
	if r.Installed {
		return r.State
	}
	return "not installed"
}

func (r Runner) startType() string {
	if r.Installed {
		return r.StartType
	}
	return "absent"
}
