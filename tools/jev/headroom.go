package main

import (
	"cmp"
	"fmt"
	"path/filepath"
	"time"

	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// readyWait is how long a started proxy has to answer /health before the
// launch gives up on it and goes direct.
const readyWait = 60 * time.Second

// readyPoll is how often the launch asks a starting proxy whether it is ready.
const readyPoll = 500 * time.Millisecond

// proxyFile is one of the proxy's own files. The live verification hands a
// runner a folder of its own through JEV_HEADROOM_STATE_DIR.
func (w World) proxyFile(name string) string {
	dir := cmp.Or(w.Environ["JEV_HEADROOM_STATE_DIR"], filepath.Join(w.Home, ".cache", "jev"))
	return filepath.Join(dir, name)
}

// proxyPort is the port to route through, or 0 to go direct. A launch goes
// direct unless it asks with JEV_HEADROOM=on. No headroom, a busy lock or any
// failure on the way also mean "no proxy". None of them ever stops the launch.
//
// A proxy that answers is used without the launch lock, so any number of
// workers that start together share it. The lock is only for starting one
// (glossary: Spec/proxy_handover.qnt, shares_ready).
func (w World) proxyPort(started func(port int)) int {
	if !proxy.Asked(w.Environ) {
		return 0
	}
	exe, _ := w.Host.Look("headroom")
	plan := w.proxyPlan(exe)
	if !plan.NeedsLock() {
		w.tell(plan.Notice...)
		return plan.Port
	}
	release, taken := w.Proxy.Lock(w.proxyFile(proxy.LockFile))
	if !taken {
		w.tell("Jev: another launch is starting the proxy; launching without it")
		return 0
	}
	defer release()
	// Look again: the launch that held the lock until now may have readied one.
	plan = w.proxyPlan(exe)
	w.tell(plan.Notice...)
	switch plan.Action {
	case proxy.Direct, proxy.Reuse:
		return plan.Port
	case proxy.Wait:
		// Somebody else started that process, so there is only the clock to
		// watch. The assumption the model names is that a proxy answers within
		// the limit or never.
		if w.awaitProxy(plan.Port, func() bool { return true }, plan.Until) {
			return plan.Port
		}
		w.tell(fmt.Sprintf("Jev: nothing came up on port %d; starting a proxy", plan.Port))
	}
	return w.startProxy(exe, started)
}

// proxyPlan looks at the record and at the port it names.
func (w World) proxyPlan(exe string) proxy.Plan {
	recorded := w.recordedProxy()
	return proxy.Choose(exe, recorded, w.health(recorded.Port), w.Clock.Now(), readyWait)
}

// health asks a port for a proxy. Port 0 is a record without one: nobody is
// there to ask, and some systems let such a connection hang until it times out.
func (w World) health(port int) proxy.Health {
	if port == 0 {
		return proxy.Health{}
	}
	return w.Proxy.Health(port)
}

func (w World) recordedProxy() proxy.Record {
	return proxy.ReadRecord(w.Proxy.ReadRecord(w.proxyFile(proxy.RecordFile)))
}

// startProxy starts a proxy of our own and waits until it answers. The caller
// holds the launch lock.
//
// The port is recorded before the proxy starts: a launch that dies while it
// waits leaves a proxy the next launch can still find. A proxy that did not
// come up takes its record with it, or the next launch would wait for it.
func (w World) startProxy(exe string, started func(port int)) int {
	port, err := w.Proxy.FreePort()
	if err != nil {
		w.tell(fmt.Sprintf("Jev: no free port for headroom (%v); launching without it", err))
		return 0
	}
	if err := w.recordProxy(port); err != nil {
		w.tell(fmt.Sprintf("Jev: cannot record the headroom port (%v); launching without it", err))
		return 0
	}
	log := w.proxyFile(proxy.LogFile)
	running, err := w.Proxy.Start(proxy.Command(exe, port), proxy.Env(w.Environ), log)
	if err != nil {
		w.forgetProxy()
		w.tell(fmt.Sprintf("Jev: headroom proxy did not start (%v); launching without it", err))
		return 0
	}
	if !w.awaitProxy(port, running.Alive, w.Clock.Now().Add(readyWait)) {
		// Stop it before its record goes: a launch that dies in between leaves
		// a record of nothing, not a proxy without a record.
		running.Stop()
		w.forgetProxy()
		w.tell(fmt.Sprintf("Jev: headroom proxy did not get ready on port %d (see %s); "+
			"launching without it", port, log))
		return 0
	}
	running.Release()
	started(port)
	return port
}

func (w World) recordProxy(port int) error {
	return w.Proxy.WriteRecord(w.proxyFile(proxy.RecordFile), proxy.WriteRecord(port, w.Clock.Now()))
}

// forgetProxy clears the record of a proxy that is not there.
func (w World) forgetProxy() {
	if err := w.recordProxy(0); err != nil {
		w.tell(fmt.Sprintf("Jev: cannot clear the headroom record (%v); "+
			"the next launch may wait for a proxy that is gone", err))
	}
}

// awaitProxy asks a starting proxy until it answers, it is gone, or its time
// is up. The answer is asked for before anything else is looked at.
func (w World) awaitProxy(port int, alive func() bool, until time.Time) bool {
	for {
		health := w.health(port)
		switch proxy.Look(health, alive(), w.Clock.Now(), until) {
		case proxy.Ready:
			return true
		case proxy.GivenUp:
			return false
		case proxy.Starting:
			w.Clock.Sleep(readyPoll)
		}
	}
}

// headroomEnv routes a launch through the proxy when one can be had. Only this
// process and the workers it starts: a base URL of our own turns Remote Control
// off, so a plain `claude` stays direct.
func (w World) headroomEnv(host string, env map[string]string) map[string]string {
	port := w.proxyPort(func(port int) {
		if proxy.OpensDashboard(w.Platform, w.Environ) {
			w.Browser.Open(proxy.DashboardURL(port))
		}
	})
	env, notice := proxy.HostEnv(host, env, port)
	w.tell(notice...)
	return env
}

// dashboard opens the dashboard of the proxy a launch recorded.
func (w World) dashboard() int {
	exe, _ := w.Host.Look("headroom")
	recorded := w.recordedProxy().Port
	command, err := proxy.DashboardPlan(exe, recorded, w.health(recorded))
	if err != nil {
		w.tell(err.Error())
		return 1
	}
	code, err := w.Host.Replace(command, w.Environ)
	if err != nil {
		w.tell(fmt.Sprintf("headroom dashboard: %v", err))
		return 1
	}
	return code
}
