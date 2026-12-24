package status

import (
	"strings"
	"testing"
)

func working() Windows {
	return Windows{
		Distro: "Ubuntu", Running: true,
		Sweep: Task{
			Name: "dotfiles-runner-gc", Registered: true, State: "Ready", Logon: "S4U",
			Execute: `C:\tools\run-hidden.exe`, Ran: true, Result: 0, Last: "2026-12-24 03:00", Next: "2026-12-24 04:00",
		},
		Autostart: Task{
			Name: "dotfiles-wsl-autostart", Registered: true, State: "Running", Logon: "InteractiveToken",
			Triggers: []string{logonTrigger}, Execute: `C:\tools\run-hidden.exe`, Ran: true, Result: stillRunning,
		},
		Runners: []Runner{{
			At: `C:\Users\ci\actions-runner-win`, Configured: true,
			Service: "actions.runner.o-r.win", Installed: true, State: "Running", StartType: "Automatic",
			Hook: `C:\repo\scripts\runner_gc_win.ps1`, Since: 4,
		}},
		Disk: "C: 600G free of 1.9T",
	}
}

func TestAWorkingWindowsSideRaisesNothing(t *testing.T) {
	lines := working().Lines()
	if got := Worst(lines); got != Good {
		t.Errorf("worst %d:\n%s", got, text(lines))
	}
}

func TestEachBrokenPartOfTheWindowsSideIsReported(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*Windows)
		want   string
	}{
		"the distro is down":   {func(w *Windows) { w.Running = false }, "distro 'Ubuntu': stopped"},
		"no sweep task":        {func(w *Windows) { w.Sweep.Registered = false }, "'dotfiles-runner-gc' is not registered"},
		"a signed-in task":     {func(w *Windows) { w.Sweep.Logon = "InteractiveToken" }, "only while that account is signed in"},
		"the sweep failed":     {func(w *Windows) { w.Sweep.Result = 1 }, "last run: 2026-12-24 03:00 (result 1)"},
		"the sweep never ran":  {func(w *Windows) { w.Sweep.Ran = false }, "never since it was registered"},
		"no autostart task":    {func(w *Windows) { w.Autostart.Registered = false }, "'dotfiles-wsl-autostart' is not registered"},
		"no logon trigger":     {func(w *Windows) { w.Autostart.Triggers = nil }, "no logon trigger"},
		"the autostart failed": {func(w *Windows) { w.Autostart.Result = 7 }, "autostart last run:"},
		"a window opens":       {func(w *Windows) { w.Sweep.Execute = `C:\tools\gc.exe` }, "starts C:\\tools\\gc.exe itself"},
		"never configured":     {func(w *Windows) { w.Runners[0].Configured = false }, "was never configured"},
		"no service":           {func(w *Windows) { w.Runners[0].Installed = false }, "is not installed and no listener runs"},
		"a disabled service":   {func(w *Windows) { w.Runners[0].State, w.Runners[0].StartType = "Stopped", "Disabled" }, "offline without a word"},
		"a stopped service":    {func(w *Windows) { w.Runners[0].State = "Stopped" }, "and no listener"},
		"a refused hook":       {func(w *Windows) { w.Runners[0].Rejected = 2 }, "hook REJECTED in 2 of the 4 job(s)"},
	} {
		t.Run(name, func(t *testing.T) {
			side := working()
			c.change(&side)
			lines := side.Lines()
			if got := text(lines); !strings.Contains(got, c.want) {
				t.Errorf("%q is missing:\n%s", c.want, got)
			}
			if got := Worst(lines); got <= Good {
				t.Errorf("worst %d", got)
			}
		})
	}
}

// What nobody could read is neither right nor wrong: the report says so once,
// and judges what else it knows about the task.
func TestSettingsThatCouldNotBeReadAreNoVerdict(t *testing.T) {
	for name, task := range map[string]func(*Windows) *Task{
		"dotfiles-runner-gc":       func(w *Windows) *Task { return &w.Sweep },
		"dotfiles-wsl-autostart":   func(w *Windows) *Task { return &w.Autostart },
		"dotfiles-runner-watchdog": func(w *Windows) *Task { return &w.Others[0] },
	} {
		t.Run(name, func(t *testing.T) {
			side := working()
			side.Others = []Task{{Name: "dotfiles-runner-watchdog", Registered: true, Execute: `C:\tools\run-hidden.exe`}}
			shut := task(&side)
			shut.Logon, shut.Triggers, shut.Execute, shut.Unread = "", nil, "", "XML syntax error on line 3"
			lines := side.Lines()
			got := text(lines)
			if Worst(lines) != Doubt || strings.Count(got, "WARN") != 1 {
				t.Errorf("worst %d, want one doubt:\n%s", Worst(lines), got)
			}
			if !strings.Contains(got, name+": its settings could not be read (XML syntax error on line 3)") {
				t.Errorf("%s", got)
			}
		})
	}
	side := working()
	side.Sweep.Unread, side.Sweep.Result = "x", 1
	if got := text(side.Lines()); !strings.Contains(got, "(result 1)") {
		t.Errorf("the last run is hidden as well:\n%s", got)
	}
}

// A machine without a native runner is not broken: the distro may hold the
// only one.
func TestAMachineWithoutANativeRunnerSaysSoWithoutAnAlarm(t *testing.T) {
	side := working()
	side.Runners = nil
	lines := side.Lines()
	if got := text(lines); !strings.Contains(got, "no native Windows runner is installed") {
		t.Errorf("%s", got)
	}
	if got := Worst(lines); got != Good {
		t.Errorf("worst %d", got)
	}
}

// This machine moves between the service and an interactive run on purpose, so
// the state of the service alone must not raise an alarm that always stands.
func TestAListenerOutsideTheServiceIsJudgedOnTheLogonTask(t *testing.T) {
	side := working()
	side.Runners[0].State, side.Runners[0].Listeners = "Stopped", 1
	if got := text(side.Lines()); !strings.Contains(got, "runs outside it") {
		t.Errorf("%s", got)
	}
	side.Runners[0].Interactive = true
	lines := side.Lines()
	if got := Worst(lines); got != Good {
		t.Errorf("worst %d:\n%s", got, text(lines))
	}
}

// The task that holds the distro open runs for as long as the session lasts,
// so Task Scheduler turning down a second start is the defence working.
func TestASecondStartOfTheAutostartTaskIsNoFailure(t *testing.T) {
	side := working()
	side.Autostart.Result = startRefused
	lines := side.Lines()
	if got := Worst(lines); got != Good {
		t.Errorf("worst %d:\n%s", got, text(lines))
	}
	side.Running = false
	if got := Worst(side.Lines()); got != Broken {
		t.Errorf("a distro that is down: worst %d", got)
	}
}

// A listener outside a service that is not installed at all still says so,
// and the logon task still decides whether that is deliberate.
func TestAServiceThatIsNotInstalledIsNamedAsAbsent(t *testing.T) {
	side := working()
	side.Runners[0].Installed, side.Runners[0].Listeners = false, 1
	if got := text(side.Lines()); !strings.Contains(got, "service: not installed but Runner.Listener runs outside it") {
		t.Errorf("%s", got)
	}
	side.Runners[0].Interactive = true
	if got := text(side.Lines()); !strings.Contains(got, "(service absent)") {
		t.Errorf("%s", got)
	}
}

// Without a listener the interactive mode proves nothing: the runner is
// simply unreachable.
func TestTheInteractiveModeNeedsAListener(t *testing.T) {
	side := working()
	side.Runners[0].Installed, side.Runners[0].Listeners, side.Runners[0].Interactive = false, 0, true
	lines := side.Lines()
	if got := text(lines); !strings.Contains(got, "is not installed and no listener runs") {
		t.Errorf("%s", got)
	}
	if got := Worst(lines); got != Broken {
		t.Errorf("worst %d", got)
	}
}
