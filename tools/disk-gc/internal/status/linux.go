package status

import (
	"strings"
)

// Payload is one of the files that the install of the sweep leaves in the
// distro.
type Payload struct {
	Path string
	// Runnable says that the file is there and may be started.
	Runnable bool
}

// Install is one runner install, with what its hook proved.
type Install struct {
	// At is the folder of the install.
	At string
	// Hook is the value of ACTIONS_RUNNER_HOOK_JOB_COMPLETED in its .env.
	Hook string
	// Rejected and Since count the logs of the jobs that ran after the hook
	// was last set.
	Rejected, Since int
	// Unread are the files of this install that are there and could not be
	// read. While one of them is shut, nothing else about the install is
	// claimed.
	Unread []Unread
}

// Linux is what the Linux side of a machine answered about itself.
type Linux struct {
	// Timer is the answer of `systemctl is-active`, Enabled that of
	// `systemctl is-enabled`, and Schedule the line of `systemctl
	// list-timers`.
	Timer, Enabled, Schedule string
	// Result is what the last unattended sweep ended with.
	Result string
	// Journal is what the service wrote in the last day.
	Journal string
	// Payloads are the files that the install leaves.
	Payloads []Payload
	// Legacy says that the payload without an ending is still there. The
	// runner refuses it as a hook.
	Legacy bool
	// Installs are the runners of this side.
	Installs []Install
	// System is the answer of `systemctl is-system-running`, Units the number
	// of runner services that systemd loaded, Listeners the number of
	// Runner.Listener processes, and Keepalive that of the clients that hold
	// the distro open.
	System    string
	Units     int
	Listeners int
	Keepalive int
	// Disk is what `df` said about the root of this side.
	Disk string
}

// Lines is the report of the Linux side.
func (l Linux) Lines() []Line {
	lines := []Line{l.timer(), l.lastRun(), l.collected()}
	for _, payload := range l.Payloads {
		if payload.Runnable {
			lines = append(lines, good("payload: %s", payload.Path))
			continue
		}
		lines = append(lines, broken("payload: %s missing (run: just runner-gc-install)", payload.Path))
	}
	if l.Legacy {
		lines = append(lines, doubt("the payload without an ending is still there; the runner refuses it as a hook"))
	}
	for _, install := range l.Installs {
		if shut := Unreadable(install.Unread); len(shut) > 0 {
			lines = append(lines, shut...)
			continue
		}
		lines = append(lines, Hook(install.At+"/.env", install.Hook))
		if install.Hook == "" {
			// Without a hook the jobs prove nothing, and a green line under
			// a red one reads as proof that the sweep runs.
			continue
		}
		lines = append(lines, HookProof(install.Rejected, install.Since))
	}
	lines = append(lines, l.system()...)
	lines = append(lines, l.keepalive(), note("disk: %s", l.Disk))
	return lines
}

func (l Linux) timer() Line {
	if l.Timer != "active" {
		return broken("timer: not active (run: just runner-gc-install)")
	}
	if l.Schedule == "" {
		return good("timer: active (%s)", l.Enabled)
	}
	return good("timer: active (%s) — %s", l.Enabled, l.Schedule)
}

func (l Linux) lastRun() Line {
	if l.Result == "success" {
		return good("last timer run: success")
	}
	if l.Result == "" {
		return doubt("last timer run: unknown")
	}
	return doubt("last timer run: %s", l.Result)
}

// collected counts the effect, not the wiring: an unattended sweep that starts
// says so, and one that found a job says that instead.
func (l Linux) collected() Line {
	swept := count(l.Journal, "start (retention")
	skipped := count(l.Journal, "SKIP:")
	if swept > 0 {
		return good("timer runs in 24h: %d collected, %d skipped (a job was running)", swept, skipped)
	}
	return doubt("timer runs in 24h: 0 collected, %d skipped — jobs may be running back to back", skipped)
}

// system judges the way the runner comes back after a restart. A glob that
// matches nothing is not an answer, so the units are counted.
func (l Linux) system() []Line {
	var lines []Line
	if l.System != "running" && l.System != "degraded" {
		state := l.System
		if state == "" {
			state = "absent"
		}
		lines = append(lines, broken("systemd: %s — run: just wsl-conf, then wsl --shutdown", state))
	}
	if l.Units == 0 {
		return append(lines, broken("runner service: no actions.runner.* unit is loaded"))
	}
	switch {
	case l.Listeners > 1:
		return append(lines, broken("runner: %d Runner.Listener processes — one was started outside systemd", l.Listeners))
	case l.Listeners == 1:
		return append(lines, good("runner: a single Runner.Listener"))
	}
	return append(lines, doubt("runner: no Runner.Listener — is the service down?"))
}

// keepalive: WSL stops a distro about a minute after its last client leaves,
// and a service inside it is not a client.
func (l Linux) keepalive() Line {
	if l.Keepalive >= 1 {
		return good("keepalive: attached — the distro outlives a closed terminal")
	}
	return doubt("keepalive: not attached — the distro stops about a minute after the last terminal closes (run: just runner-gc-install)")
}

func count(text, needle string) int {
	found := 0
	for line := range strings.SplitSeq(text, "\n") {
		if strings.Contains(line, needle) {
			found++
		}
	}
	return found
}
