package main

import (
	"fmt"
	"time"

	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// readyWait is how long a started proxy has to answer /health before the
// launch gives up on it and goes direct.
const readyWait = 60 * time.Second

// readyPoll is how often the launch asks a starting proxy whether it is ready.
const readyPoll = 500 * time.Millisecond

// proxyPort is the port to route through, or 0 to go direct. JEV_HEADROOM=off,
// no headroom, a busy lock or any failure on the way all mean "no proxy". None
// of them ever stops the launch.
//
// The order is: take the lock, look at the record, and write the port we are
// about to use before the proxy is started. A launch that dies after that
// leaves a proxy the next launch can still find. The gap that remains is a
// proxy that died while still starting up: the next launch reads it as absent
// and starts its own (glossary: Spec/proxy_handover.qnt, recorded_first).
func (w World) proxyPort(started func(port int)) int {
	if proxy.Disabled(w.Environ) {
		return 0
	}
	exe, found := w.Host.Look("headroom")
	if !found {
		fmt.Fprintln(w.Err, "Jev: headroom not found; launching without it")
		return 0
	}
	release, taken := w.Proxy.Lock(proxy.LockPath(w.Home, w.Environ))
	if !taken {
		fmt.Fprintln(w.Err, "Jev: another launch is starting the proxy; launching without it")
		return 0
	}
	defer release()
	record := proxy.StatePath(w.Home, w.Environ)
	recorded := proxy.ReadRecord(w.Proxy.ReadRecord(record))
	action, port, why := proxy.Choose(exe, recorded, w.health(recorded.Port),
		w.Clock.Now(), readyWait)
	switch action {
	case proxy.Direct:
		fmt.Fprintf(w.Err, "Jev: %s\n", why)
		return 0
	case proxy.Reuse:
		return port
	case proxy.Wait:
		fmt.Fprintf(w.Err, "Jev: %s\n", why)
		if w.waitForRecorded(recorded) {
			return port
		}
		// The limit has passed and nothing came up: the record is dead. Clear
		// it before starting our own, so a launch that dies between here and
		// the new record does not send the next one back to this port.
		fmt.Fprintf(w.Err, "Jev: nothing came up on port %d; starting a proxy\n", port)
		if err := w.Proxy.WriteRecord(record, proxy.WriteRecord(0, w.Clock.Now())); err != nil {
			fmt.Fprintf(w.Err, "Jev: cannot clear the headroom record (%v); "+
				"launching without it\n", err)
			return 0
		}
	}
	port, err := w.Proxy.FreePort()
	if err != nil {
		fmt.Fprintf(w.Err, "Jev: no free port for headroom (%v); launching without it\n", err)
		return 0
	}
	// Write the record first: a launch that dies between here and the proxy
	// being ready still leaves a port the next launch looks at.
	if err := w.Proxy.WriteRecord(record, proxy.WriteRecord(port, w.Clock.Now())); err != nil {
		fmt.Fprintf(w.Err, "Jev: cannot record the headroom port (%v); launching without it\n", err)
		return 0
	}
	log := proxy.LogPath(w.Home, w.Environ)
	running, err := w.Proxy.Start(proxy.Command(exe, port), proxy.Env(w.Environ), log)
	if err != nil {
		fmt.Fprintf(w.Err, "Jev: headroom proxy did not start (%v); launching without it\n", err)
		return 0
	}
	if !w.waitReady(running, port) {
		// Never leave behind a proxy that is not going to serve anyone.
		running.Stop()
		fmt.Fprintf(w.Err, "Jev: headroom proxy did not get ready on port %d (see %s); "+
			"launching without it\n", port, log)
		return 0
	}
	running.Release()
	if started != nil {
		started(port)
	}
	return port
}

// waitForRecorded waits for a proxy somebody else started to answer /health,
// for whatever is left of the limit, holding the launch lock. We did not start
// that process, so there is nothing to watch but the clock and the record's own
// moment; the assumption the model names is that a proxy answers within the
// limit or never (glossary: Spec/proxy_handover.qnt, waits_for_record).
func (w World) waitForRecorded(record proxy.Record) bool {
	for {
		if w.health(record.Port).IsHeadroom() {
			return true
		}
		if !record.Fresh(w.Clock.Now(), readyWait) {
			return false
		}
		w.Clock.Sleep(readyPoll)
	}
}

// waitReady waits for the proxy to answer /health. It stops waiting as soon as
// the process is gone: a proxy that dies at once must not cost a minute.
func (w World) waitReady(running StartedProxy, port int) bool {
	deadline := w.Clock.Now().Add(readyWait)
	for {
		if w.health(port).IsHeadroom() {
			return true
		}
		if !running.Alive() {
			return false
		}
		if !w.Clock.Now().Before(deadline) {
			return false
		}
		w.Clock.Sleep(readyPoll)
	}
}

func (w World) health(port int) proxy.Health {
	if port <= 0 {
		return proxy.Health{}
	}
	return w.Proxy.Health(port)
}

// headroomEnv routes a launch through the proxy when one can be had. Only this
// process and the workers it starts: a base URL of our own turns Remote Control
// off, so a plain `claude` stays direct. Pi's own traffic stays direct too; the
// proxy is readied there for its Codex workers.
func (w World) headroomEnv(host string, env map[string]string) map[string]string {
	port := w.proxyPort(func(port int) {
		if proxy.DashboardWanted(w.Environ) && proxy.CanOpenBrowser(w.Platform, w.Environ) {
			w.Browser.Open(proxy.DashboardURL(port))
		}
	})
	if port == 0 {
		return env
	}
	fmt.Fprintf(w.Err, "Headroom: %s\n", proxy.URL(port))
	fmt.Fprintf(w.Err, "Headroom dashboard: %s\n", proxy.DashboardURL(port))
	if host != "claude" {
		return env
	}
	return proxy.ClaudeEnv(env, port)
}

// dashboard opens the dashboard of the proxy a launch recorded.
func (w World) dashboard() int {
	exe, found := w.Host.Look("headroom")
	if !found {
		fmt.Fprintln(w.Err, "headroom not found: mise install")
		return 1
	}
	recorded := proxy.ReadRecord(w.Proxy.ReadRecord(proxy.StatePath(w.Home, w.Environ))).Port
	command, hint := proxy.DashboardPlan(exe, recorded, w.health(recorded))
	if command == nil {
		fmt.Fprintln(w.Err, hint)
		return 1
	}
	code, err := w.Host.Replace(command, w.Environ)
	if err != nil {
		fmt.Fprintf(w.Err, "headroom dashboard: %v\n", err)
		return 1
	}
	return code
}
