package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/fake"
)

const identity = `{"agentName": "ci box", "gitHubUrl": "https://github.com/an-org"}`

// linuxAnswers is a Linux side on which the sweep really happens.
func linuxAnswers() map[string]fake.Answer {
	return map[string]fake.Answer{
		"systemctl is-active runner-gc.timer":                          {Out: "active\n"},
		"systemctl is-enabled runner-gc.timer":                         {Out: "enabled\n"},
		"systemctl list-timers runner-gc.timer --no-pager --no-legend": {Out: "Wed 04:00 1h left Tue 03:00 2min ago\n"},
		"systemctl show runner-gc.service -p Result --value":           {Out: "success\n"},
		"journalctl -u runner-gc.service --since -24 hours -o cat": {
			Out: "[runner-gc] start (retention=2h)\n[runner-gc] SKIP: a job\n",
		},
		"systemctl is-system-running": {Out: "running\n"},
		"systemctl list-units --type=service --all --no-legend --plain actions.runner.*": {
			Out: "actions.runner.an-org.ci_box.service loaded active running\n",
		},
		"pgrep -fc dotfiles-wsl-keepaliv[e]": {Out: "1\n"},
		"df -h /":                            {Out: "Filesystem Size Used Avail Use% Mounted\n/dev/sdc 1007G 40G 916G 5% /\n"},
		"gh api --paginate orgs/an-org/actions/runners --jq .runners[] | [.name, .status, (.busy|tostring)] | @tsv": {
			Out: "ci box\tonline\tfalse\n",
		},
	}
}

// configure writes the files that say how a runner of this install is wired.
func (h *host) configure(t *testing.T, hook string) {
	t.Helper()
	write(t, h.at(".runner"), identity)
	write(t, h.at(".env"), "A=1\nACTIONS_RUNNER_HOOK_JOB_COMPLETED="+hook+"\n")
	write(t, h.at("_diag/Worker_1.log"), "a job ran\n")
	// The .env is dated back, so that the log of the job counts as newer.
	age(t, h.at(".env"), time.Minute)
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func (h *host) report(t *testing.T, args ...string) (out string, code int) {
	t.Helper()
	var stdout, stderr strings.Builder
	code = run(append([]string{"status"}, args...), h.machine, &stdout, &stderr)
	if stderr.String() != "" {
		t.Errorf("on stderr: %s", stderr.String())
	}
	for _, name := range append(h.kept, h.old...) {
		if _, err := os.Stat(h.at(name)); err != nil {
			t.Errorf("the report deleted something: %v", err)
		}
	}
	return stdout.String(), code
}

func TestTheReportOfALinuxSideReadsEverythingAndDeletesNothing(t *testing.T) {
	h := newHost(t)
	h.configure(t, "/usr/local/bin/runner-gc.sh")
	h.fakes.Answers = linuxAnswers()
	out, code := h.report(t)
	if code != 0 {
		t.Errorf("exit %d\n%s", code, out)
	}
	for _, want := range []string{
		"timer: active (enabled)",
		"last timer run: success",
		"timer runs in 24h: 1 collected, 1 skipped",
		"hook: /usr/local/bin/runner-gc.sh",
		"hook: accepted in all 1 job(s)",
		"runner: a single Runner.Listener",
		"keepalive: attached",
		"40G used, 916G free (5%)",
		"ci box: online",
		"Collect now: just runner-gc",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
}

func TestTheReportNamesWhatIsBroken(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*testing.T, *host)
		want   string
	}{
		"a hook with no ending": {func(t *testing.T, h *host) { h.configure(t, "/usr/local/bin/runner-gc") }, "missing a .sh/.ps1/.js ending"},
		"no timer": {func(_ *testing.T, h *host) {
			h.fakes.Answers["systemctl is-active runner-gc.timer"] = fake.Answer{Out: "inactive\n"}
		}, "timer: not active"},
		"no unit": {func(_ *testing.T, h *host) {
			h.fakes.Answers["systemctl list-units --type=service --all --no-legend --plain actions.runner.*"] = fake.Answer{}
		}, "no actions.runner.* unit is loaded"},
		"the server lost it": {func(_ *testing.T, h *host) {
			h.fakes.Answers["gh api --paginate orgs/an-org/actions/runners --jq .runners[] | [.name, .status, (.busy|tostring)] | @tsv"] = fake.Answer{Out: "ci box\toffline\tfalse\n"}
		}, "a lost session"},
		"the server cannot be asked": {func(_ *testing.T, h *host) {
			h.fakes.Answers["gh api --paginate orgs/an-org/actions/runners --jq .runners[] | [.name, .status, (.busy|tostring)] | @tsv"] = fake.Answer{Code: 1}
		}, "unchecked for 'an-org'"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			h.configure(t, "/usr/local/bin/runner-gc.sh")
			h.fakes.Answers = linuxAnswers()
			c.change(t, h)
			out, _ := h.report(t)
			if !strings.Contains(out, c.want) {
				t.Errorf("no %q in\n%s", c.want, out)
			}
		})
	}
}

// The runner names the path it refused, so a job log that merely quotes the
// sentence does not turn the report red.
func TestOnlyARefusalOfThisHookCounts(t *testing.T) {
	h := newHost(t)
	h.configure(t, "/usr/local/bin/runner-gc.sh")
	h.fakes.Answers = linuxAnswers()
	write(t, h.at("_diag/Worker_1.log"), "a pull request quoting 'x is not a valid path to a script'\n")
	if out, _ := h.report(t); !strings.Contains(out, "accepted in all 1 job(s)") {
		t.Errorf("%s", out)
	}
	write(t, h.at("_diag/Worker_1.log"), "/usr/local/bin/runner-gc.sh is not a valid path to a script\n")
	if out, _ := h.report(t); !strings.Contains(out, "hook REJECTED in 1 of the 1 job(s)") {
		t.Errorf("%s", out)
	}
}

// wsl.exe answers in UTF-16, and the distro's own report travels through this
// program to the reader. A terminal that gets those zero bytes shows every
// letter with a hole beside it.
func TestWhatTheDistroSaysReachesTheReaderAsLetters(t *testing.T) {
	h := newHost(t)
	h.windows(t)
	h.configure(t, `C:\repo\scripts\runner_gc_win.ps1`)
	h.fakes.Answers = windowsAnswers()
	h.fakes.Answers[wslStatus] = fake.Answer{Out: "  O\x00K\x00 \x00t\x00h\x00e\x00 \x00d\x00i\x00s\x00t\x00r\x00o\x00\n\x00"}
	out, _ := h.report(t)
	if strings.Contains(out, "\x00") {
		t.Errorf("zero bytes reached the reader: %q", out)
	}
	if !strings.Contains(out, "OK the distro") {
		t.Errorf("%q", out)
	}
}

// A file that is there and stays shut is not a file that was never written.
// The report names it and claims nothing else about that install, because
// "never configured" would send a reader to the installer instead of to the
// rights of the file.
func TestAFileOfAnInstallThatStaysShutIsNamedAsSuch(t *testing.T) {
	t.Run("the .env of a Linux side", func(t *testing.T) {
		h := newHost(t)
		h.configure(t, "/usr/local/bin/runner-gc.sh")
		h.fakes.Answers = linuxAnswers()
		shut(t, h.at(".env"))
		out, _ := h.report(t)
		if !strings.Contains(out, h.at(".env")+" is there and could not be read") {
			t.Errorf("%s", out)
		}
		if strings.Contains(out, "hook: ") {
			t.Errorf("still judges the hook\n%s", out)
		}
	})
	t.Run("the .runner of a Windows side", func(t *testing.T) {
		h := newHost(t)
		h.windows(t)
		h.configure(t, `C:\repo\scripts\runner_gc_win.ps1`)
		h.fakes.Answers = windowsAnswers()
		shut(t, h.at(".runner"))
		out, _ := h.report(t)
		if !strings.Contains(out, h.at(".runner")+" is there and could not be read") {
			t.Errorf("%s", out)
		}
		if strings.Contains(out, "was never configured") {
			t.Errorf("still calls it unconfigured\n%s", out)
		}
	})
}

// shut puts a folder where a file was. Every system refuses to read one as a
// file, and no test needs rights that a runner of this repository cannot give
// itself.
func shut(t *testing.T, path string) {
	t.Helper()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// The side that asks the server needs the runners of the other side, and asks
// for them instead of reading them out of a report meant for a person.
func TestTheRunnersOfASideTravelAsTheirOwnAnswer(t *testing.T) {
	h := newHost(t)
	h.configure(t, "/usr/local/bin/runner-gc.sh")
	h.fakes.Answers = linuxAnswers()
	out, code := h.report(t, "--identities")
	if code != 0 || out != "ci box\thttps://github.com/an-org\ttrue\n" {
		t.Errorf("exit %d: %q", code, out)
	}
}

// The report of the other side shows this one under its own heading, and asks
// the server itself.
func TestOneSideAloneIsAskedForItsLinesOnly(t *testing.T) {
	h := newHost(t)
	h.configure(t, "/usr/local/bin/runner-gc.sh")
	h.fakes.Answers = linuxAnswers()
	out, code := h.report(t, "--side")
	if code != 0 || !strings.Contains(out, "timer: active (enabled)") {
		t.Errorf("exit %d\n%s", code, out)
	}
	for _, other := range []string{"──", "disk-GC status", "GitHub", "Collect now"} {
		if strings.Contains(out, other) {
			t.Errorf("%q does not belong to one side\n%s", other, out)
		}
	}
	for _, line := range h.fakes.Ran {
		if strings.HasPrefix(line, "gh ") {
			t.Errorf("asked the server: %s", line)
		}
	}
}

// Each command is for the side that the reader sits on.
func TestALostSessionNamesACommandThatWorksWhereItIsRead(t *testing.T) {
	const listing = "gh api --paginate orgs/an-org/actions/runners --jq .runners[] | [.name, .status, (.busy|tostring)] | @tsv"
	t.Run("on Linux", func(t *testing.T) {
		h := newHost(t)
		h.configure(t, "/usr/local/bin/runner-gc.sh")
		h.fakes.Answers = linuxAnswers()
		h.fakes.Answers[listing] = fake.Answer{Out: "ci box\toffline\tfalse\n"}
		if out, _ := h.report(t); !strings.Contains(out, ": sudo systemctl restart actions.runner.an-org.ci_box.service") {
			t.Errorf("%s", out)
		}
	})
	t.Run("on Windows for the distro", func(t *testing.T) {
		h := newHost(t)
		h.windows(t)
		h.configure(t, `C:\repo\scripts\runner_gc_win.ps1`)
		h.fakes.Answers = windowsAnswers()
		h.fakes.Answers[listing] = fake.Answer{Out: "ci box\tonline\tfalse\nwsl box\toffline\tfalse\n"}
		out, _ := h.report(t)
		if !strings.Contains(out, ": wsl -d Ubuntu-26.04 -u root -e systemctl restart actions.runner.an-org.wsl_box.service") {
			t.Errorf("%s", out)
		}
	})
}

func TestAReportThatWasAskedForNothingKnownSaysSo(t *testing.T) {
	h := newHost(t)
	var stdout, stderr strings.Builder
	if code := run([]string{"status", "--all"}, h.machine, &stdout, &stderr); code != 2 {
		t.Errorf("exit %d", code)
	}
	if !strings.Contains(stdout.String(), "usage: disk-gc status") {
		t.Errorf("%q", stdout.String())
	}
}

const sweepXML = `<?xml version="1.0" encoding="UTF-16"?>
<Task><Triggers><CalendarTrigger/></Triggers>
<Principals><Principal><UserId>HOST\ci</UserId><LogonType>S4U</LogonType></Principal></Principals>
<Actions><Exec><Command>C:\tools\run-hidden.exe</Command></Exec></Actions></Task>`

const autostartXML = `<?xml version="1.0" encoding="UTF-16"?>
<Task><Triggers><LogonTrigger/></Triggers>
<Principals><Principal><UserId>HOST\ci</UserId><LogonType>InteractiveToken</LogonType></Principal></Principals>
<Actions><Exec><Command>C:\tools\run-hidden.exe</Command></Exec></Actions></Task>`

// windowsAnswers is a Windows side on which the sweep really happens. The
// times of the tasks are written in the language of the machine, which is why
// only the number beside them is read.
func windowsAnswers() map[string]fake.Answer {
	const service = "actions.runner.an-org.ci box"
	answers := map[string]fake.Answer{
		"wsl.exe --list --quiet --running":                            {Out: "Ubuntu-26.04\r\n"},
		"schtasks /query /tn dotfiles-runner-gc /xml ONE":             {Out: sweepXML},
		"schtasks /query /tn dotfiles-wsl-autostart /xml ONE":         {Out: autostartXML},
		"schtasks /query /tn dotfiles-runner-watchdog /xml ONE":       {Out: sweepXML},
		"schtasks /query /tn dotfiles-runner-interactive":             {Code: 1},
		"schtasks /query /tn dotfiles-runner-gc /fo CSV /v /nh":       {Out: `"N","\dotfiles-runner-gc","2026/12/24 4:00","準備完了","対話型","2026/12/24 3:00","0","a","b"`},
		"schtasks /query /tn dotfiles-wsl-autostart /fo CSV /v /nh":   {Out: `"N","\dotfiles-wsl-autostart","N/A","実行中","対話型","2026/12/24 3:00","267009","a","b"`},
		"schtasks /query /tn dotfiles-runner-watchdog /fo CSV /v /nh": {Out: `"N","\dotfiles-runner-watchdog","N/A","準備完了","対話型","2026/12/24 3:00","0","a","b"`},
		"sc query " + service:                                         {Out: "SERVICE_NAME: a\n  STATE : 4  RUNNING\n"},
		"sc qc " + service:                                            {Out: "[SC] ok\n  START_TYPE : 2   AUTO_START\n"},
		"gh api --paginate orgs/an-org/actions/runners --jq .runners[] | [.name, .status, (.busy|tostring)] | @tsv": {
			Out: "ci box\tonline\ttrue\nwsl box\tonline\tfalse\n",
		},
	}
	answers[wslStatus] = fake.Answer{Out: "  the distro answered\n"}
	answers[wslAsked+" --identities"] = fake.Answer{Out: "wsl box\thttps://github.com/an-org\ttrue\n"}
	return answers
}

const (
	wslAsked  = `wsl.exe -d Ubuntu-26.04 -u root -e sh -c exec "$(wslpath -u "$0")" status "$@" C:/repo/output/disk-gc/disk-gc-linux`
	wslStatus = wslAsked + " --side"
)

func TestTheReportOfWindowsReadsBothSidesAndAsksTheServerOnce(t *testing.T) {
	h := newHost(t)
	h.windows(t)
	h.configure(t, `C:\repo\scripts\runner_gc_win.ps1`)
	h.fakes.Answers = windowsAnswers()
	out, code := h.report(t)
	if code != 0 {
		t.Errorf("exit %d\n%s", code, out)
	}
	for _, want := range []string{
		"distro 'Ubuntu-26.04': running",
		"scheduled task: 準備完了",
		"principal: S4U (fires while nobody is signed in)",
		"last run: 2026/12/24 3:00 (result 0)",
		"autostart task: a logon trigger",
		"service: Running (StartType=Automatic)",
		`hook: C:\repo\scripts\runner_gc_win.ps1`,
		"the distro answered",
		"ci box: online (busy)",
		"wsl box: online",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("no %q in\n%s", want, out)
		}
	}
	asked := 0
	for _, line := range h.fakes.Ran {
		if strings.HasPrefix(line, "gh api") {
			asked++
		}
	}
	if asked != 1 {
		t.Errorf("the server was asked %d times", asked)
	}
}

func TestTheReportOfWindowsNamesWhatIsBroken(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*host)
		want   string
	}{
		"no sweep task": {func(h *host) {
			a := h.fakes.Answers
			a["schtasks /query /tn dotfiles-runner-gc /xml ONE"] = fake.Answer{Code: 1}
		}, "'dotfiles-runner-gc' is not registered"},
		"a window opens": {func(h *host) {
			a := h.fakes.Answers
			a["schtasks /query /tn dotfiles-runner-watchdog /xml ONE"] = fake.Answer{
				Out: strings.ReplaceAll(sweepXML, `C:\tools\run-hidden.exe`, `C:\tools\watch.exe`),
			}
		}, "a console window opens on every run"},
		"a disabled service": {func(h *host) {
			h.fakes.Jobs = jobs("1 0 systemd\n77 1 disk-gc\n")
			a := h.fakes.Answers
			a["sc query actions.runner.an-org.ci box"] = fake.Answer{Out: "  STATE : 1  STOPPED\n"}
			a["sc qc actions.runner.an-org.ci box"] = fake.Answer{Out: "  START_TYPE : 4   DISABLED\n"}
		}, "offline without a word"},
		"a task whose settings are garbled": {func(h *host) {
			h.fakes.Answers["schtasks /query /tn dotfiles-wsl-autostart /xml ONE"] = fake.Answer{Out: "<Task><Triggers>"}
		}, "dotfiles-wsl-autostart: its settings could not be read"},
		"the distro is down": {func(h *host) {
			a := h.fakes.Answers
			a["wsl.exe --list --quiet --running"] = fake.Answer{}
			a[wslStatus] = fake.Answer{Code: 1}
		}, "did not answer"},
	} {
		t.Run(name, func(t *testing.T) {
			h := newHost(t)
			h.windows(t)
			h.configure(t, `C:\repo\scripts\runner_gc_win.ps1`)
			h.fakes.Answers = windowsAnswers()
			c.change(h)
			out, _ := h.report(t)
			if !strings.Contains(out, c.want) {
				t.Errorf("no %q in\n%s", c.want, out)
			}
		})
	}
}
