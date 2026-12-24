package status

import (
	"strings"
	"testing"
)

// healthy is a Linux side on which everything works.
func healthy() Linux {
	return Linux{
		Timer: "active", Enabled: "enabled", Schedule: "next Wed, last Tue",
		Result:  "success",
		Journal: "start (retention=2h)\nstart (retention=2h)\nSKIP: a job\n",
		Payloads: []Payload{
			{"/usr/local/bin/disk-gc", true},
			{"/usr/local/bin/runner-gc.sh", true},
		},
		Installs: []Install{{At: "/home/ci/actions-runner", Hook: "/usr/local/bin/runner-gc.sh", Since: 3}},
		System:   "running", Units: 1, Listeners: 1, Keepalive: 1,
		Disk: "40G used, 60G avail (40%)",
	}
}

func text(lines []Line) string {
	var out []string
	for _, line := range lines {
		out = append(out, line.String())
	}
	return strings.Join(out, "\n")
}

func TestAWorkingLinuxSideRaisesNothing(t *testing.T) {
	lines := healthy().Lines()
	if got := Worst(lines); got != Good {
		t.Errorf("worst %d:\n%s", got, text(lines))
	}
	if !strings.Contains(text(lines), "2 collected, 1 skipped") {
		t.Errorf("the count of the day is missing:\n%s", text(lines))
	}
}

func TestEachBrokenPartOfTheLinuxSideIsReported(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*Linux)
		want   string
	}{
		"no timer":        {func(l *Linux) { l.Timer = "inactive" }, "timer: not active"},
		"a failed run":    {func(l *Linux) { l.Result = "exit-code" }, "last timer run: exit-code"},
		"nothing swept":   {func(l *Linux) { l.Journal = "SKIP: a job\n" }, "0 collected, 1 skipped"},
		"no payload":      {func(l *Linux) { l.Payloads[0].Runnable = false }, "missing (run: just runner-gc-install)"},
		"the old payload": {func(l *Linux) { l.Legacy = true }, "without an ending is still there"},
		"no hook":         {func(l *Linux) { l.Installs[0].Hook = "" }, "hook: not set in /home/ci/actions-runner/.env"},
		"a refused hook":  {func(l *Linux) { l.Installs[0].Rejected = 1 }, "hook REJECTED in 1 of the 3 job(s)"},
		"no systemd":      {func(l *Linux) { l.System = "" }, "systemd: absent"},
		"no unit":         {func(l *Linux) { l.Units = 0 }, "no actions.runner.* unit is loaded"},
		"two listeners":   {func(l *Linux) { l.Listeners = 2 }, "2 Runner.Listener processes"},
		"no listener":     {func(l *Linux) { l.Listeners = 0 }, "no Runner.Listener"},
		"no keepalive":    {func(l *Linux) { l.Keepalive = 0 }, "keepalive: not attached"},
	} {
		t.Run(name, func(t *testing.T) {
			side := healthy()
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

// Without a hook the jobs that ran prove nothing about it, and a green line
// below the red one would read as proof that the sweep runs.
func TestAnInstallWithoutAHookGetsNoVerdictOnItsJobs(t *testing.T) {
	side := healthy()
	side.Installs[0].Hook, side.Installs[0].Since = "", 7
	if got := text(side.Lines()); strings.Contains(got, "accepted in all") {
		t.Errorf("the jobs were counted as proof:\n%s", got)
	}
}

func TestTheLevelsRenderAsTheReportShowsThem(t *testing.T) {
	for _, c := range []struct {
		line Line
		want string
	}{
		{good("a"), "  \033[32mOK\033[0m    a"},
		{doubt("a"), "  \033[33mWARN\033[0m  a"},
		{broken("a"), "  \033[31mFAIL\033[0m  a"},
		{note("a"), "        a"},
	} {
		if got := c.line.String(); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

// systemctl says nothing about the next run while the timer is being set up.
func TestATimerWithoutASchedulePrintsNoDash(t *testing.T) {
	side := healthy()
	side.Schedule = ""
	if got := text(side.Lines()); !strings.Contains(got, "timer: active (enabled)\n") {
		t.Errorf("%s", got)
	}
}
