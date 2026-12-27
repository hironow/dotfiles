package proxy_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

func ready() proxy.Health { return proxy.Health{Service: "headroom-proxy", Ready: true} }

func TestTheProxyIsUsedOnlyWhenAsked(t *testing.T) {
	for _, value := range []string{"1", "on", "true", "yes", "ON", " on "} {
		if !proxy.Asked(map[string]string{"JEV_HEADROOM": value}) {
			t.Errorf("JEV_HEADROOM=%q left the proxy off", value)
		}
	}
	for _, value := range []string{"", "0", "off", "false", "no", "maybe"} {
		if proxy.Asked(map[string]string{"JEV_HEADROOM": value}) {
			t.Errorf("JEV_HEADROOM=%q turned the proxy on", value)
		}
	}
	if proxy.Asked(nil) {
		t.Error("a launch that said nothing turned the proxy on")
	}
}

func TestTheRecordIsOnlyAHint(t *testing.T) {
	for name, c := range map[string]struct {
		data string
		want proxy.Record
	}{
		"nothing":                     {data: ""},
		"not JSON":                    {data: "not json"},
		"a port that is not a number": {data: `{"port": "x"}`},
		"a port out of range":         {data: `{"port": 70000}`},
		"the first port out of range": {data: `{"port": 65536}`},
		"no port at all":              {data: `{}`},
		"a negative port":             {data: `{"port": -1}`},
		// A record whose port is zero is no hint, whatever else it carries.
		"a zero port with a moment": {data: `{"port": 0, "started": "2026-12-25T10:00:00Z"}`},
		"a recorded port":           {data: `{"port": 4321}`, want: proxy.Record{Port: 4321}},
		"the last port in range":    {data: `{"port": 65535}`, want: proxy.Record{Port: 65535}},
	} {
		t.Run(name, func(t *testing.T) {
			if got := proxy.ReadRecord([]byte(c.data)); got != c.want {
				t.Errorf("ReadRecord = %+v, want %+v", got, c.want)
			}
		})
	}
	at := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	if got := proxy.ReadRecord(proxy.WriteRecord(4321, at)); got.Port != 4321 {
		t.Errorf("a written record read back as %d", got.Port)
	}
}

// The moment in the record is what tells a later launch whether a port that
// does not answer yet may still be coming up. A record without a readable
// moment, including every record written before this field existed, is old.
func TestOnlyAYoungRecordIsWorthWaitingFor(t *testing.T) {
	at := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	limit := time.Minute
	for name, c := range map[string]struct {
		record proxy.Record
		now    time.Time
		want   bool
	}{
		"written this very moment": {proxy.ReadRecord(proxy.WriteRecord(4321, at)), at, true},
		"written a moment ago":     {proxy.ReadRecord(proxy.WriteRecord(4321, at)), at.Add(time.Second), true},
		"exactly at the limit":     {proxy.ReadRecord(proxy.WriteRecord(4321, at)), at.Add(limit), true},
		"one second over":          {proxy.ReadRecord(proxy.WriteRecord(4321, at)), at.Add(limit + time.Second), false},
		"a record with no moment":  {proxy.Record{Port: 4321}, at, false},
		"written in the future":    {proxy.ReadRecord(proxy.WriteRecord(4321, at.Add(time.Hour))), at, false},
		"a moment we cannot read":  {proxy.Record{Port: 4321, Started: "yesterday"}, at, false},
		"no port":                  {proxy.Record{Started: at.Format(time.RFC3339)}, at, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := c.record.Fresh(c.now, limit); got != c.want {
				t.Errorf("Fresh = %v, want %v", got, c.want)
			}
		})
	}
}

func TestOnlyAReadyHeadroomProxyIsReused(t *testing.T) {
	for name, c := range map[string]struct {
		answer string
		want   bool
	}{
		"a ready proxy":    {`{"service": "headroom-proxy", "ready": true}`, true},
		"a starting proxy": {`{"service": "headroom-proxy", "ready": false}`, false},
		"another program":  {`{"service": "something-else", "ready": true}`, false},
		"another shape":    {`{"status": "ok"}`, false},
		"not JSON at all":  {`<html>`, false},
		"nothing":          {``, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := proxy.ReadHealth([]byte(c.answer)).IsHeadroom(); got != c.want {
				t.Errorf("IsHeadroom = %v, want %v", got, c.want)
			}
		})
	}
}

// The doctor tells "nothing is there" from "something is there that is not a
// ready proxy" by the fields the answer carried, so they are read out of every
// answer that is an object.
func TestTheFieldsOfAnAnswerAreRead(t *testing.T) {
	health := proxy.ReadHealth([]byte(`{"service": "headroom-proxy", "ready": true}`))
	if !slices.Equal(health.Keys, []string{"ready", "service"}) {
		t.Errorf("the answer's fields are %v", health.Keys)
	}
	if !health.Answered {
		t.Error("an answer that was read counts as no answer")
	}
	if got := proxy.ReadHealth([]byte(`<html>`)); len(got.Keys) != 0 {
		t.Errorf("an answer that is not JSON carries the fields %v", got.Keys)
	}
}

func TestChoose(t *testing.T) {
	at := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	limit := time.Minute
	// young is a record written a second ago; old one written long before.
	young := proxy.Record{Port: 4321, Started: at.Add(-time.Second).Format(time.RFC3339)}
	old := proxy.Record{Port: 4321, Started: at.Add(-time.Hour).Format(time.RFC3339)}
	for name, c := range map[string]struct {
		exe    string
		record proxy.Record
		health proxy.Health
		want   proxy.Action
		port   int
	}{
		"headroom is not installed":  {"", young, ready(), proxy.Direct, 0},
		"the recorded proxy answers": {"headroom", young, ready(), proxy.Reuse, 4321},
		"nothing is recorded":        {"headroom", proxy.Record{}, proxy.Health{}, proxy.Start, 0},
		"no port to reuse":           {"headroom", proxy.Record{}, ready(), proxy.Start, 0},
		// The gap the model found: a proxy killed while it was still starting.
		// The next launch waits for that port instead of leaving it lost.
		"a young record that does not answer yet": {"headroom", young, proxy.Health{}, proxy.Wait, 4321},
		"an old record that does not answer":      {"headroom", old, proxy.Health{}, proxy.Start, 0},
		"an old record holding something else": {
			"headroom", old, proxy.Health{Service: "other", Ready: true}, proxy.Start, 0,
		},
		// Port zero is no port: there is nothing to reuse and nothing to wait
		// for, however young the record is or whatever answered.
		"a ready answer but no recorded port": {
			"headroom",
			proxy.Record{Started: at.Add(-time.Second).Format(time.RFC3339)},
			ready(), proxy.Start, 0,
		},
		"a young record with no port": {
			"headroom",
			proxy.Record{Started: at.Add(-time.Second).Format(time.RFC3339)},
			proxy.Health{},
			proxy.Start, 0,
		},
	} {
		t.Run(name, func(t *testing.T) {
			plan := proxy.Choose(c.exe, c.record, c.health, at, limit)
			if plan.Action != c.want || plan.Port != c.port {
				t.Errorf("Choose = (%v, %d), want (%v, %d)", plan.Action, plan.Port, c.want, c.port)
			}
			if (plan.Action == proxy.Direct || plan.Action == proxy.Wait) != (len(plan.Notice) == 1) {
				t.Errorf("going direct or waiting must come with a reason, got %q", plan.Notice)
			}
			// Only a launch that may start a proxy has to be the only one.
			if plan.NeedsLock() != (c.want == proxy.Start || c.want == proxy.Wait) {
				t.Errorf("NeedsLock = %v for %v", plan.NeedsLock(), c.want)
			}
			if c.want == proxy.Wait && !plan.Until.Equal(at.Add(limit-time.Second)) {
				t.Errorf("waits until %v, want what is left of the limit", plan.Until)
			}
		})
	}
}

func TestLookingAtAStartingProxy(t *testing.T) {
	at := time.Date(2026, 12, 25, 10, 0, 0, 0, time.UTC)
	for name, c := range map[string]struct {
		health proxy.Health
		alive  bool
		until  time.Time
		want   proxy.Progress
	}{
		"it answers":                      {ready(), true, at.Add(time.Second), proxy.Ready},
		"nothing yet":                     {proxy.Health{}, true, at.Add(time.Second), proxy.Starting},
		"another program answers":         {proxy.Health{Service: "other", Ready: true}, true, at.Add(time.Second), proxy.Starting},
		"it is gone":                      {proxy.Health{}, false, at.Add(time.Second), proxy.GivenUp},
		"its time is up":                  {proxy.Health{}, true, at, proxy.GivenUp},
		"it answers as its time runs out": {ready(), true, at, proxy.Ready},
	} {
		t.Run(name, func(t *testing.T) {
			if got := proxy.Look(c.health, c.alive, at, c.until); got != c.want {
				t.Errorf("Look = %v, want %v", got, c.want)
			}
		})
	}
}

func TestTheProxyRunsOnLoopbackWithItsBeaconOff(t *testing.T) {
	want := []string{"headroom", "proxy", "--host", "127.0.0.1", "--port", "4321"}
	if got := proxy.Command("headroom", 4321); !slices.Equal(got, want) {
		t.Errorf("Command = %v, want %v", got, want)
	}
	// Both telemetry switches, forced: the proxy reads neither Claude Code's
	// settings nor an interactive shell's environment.
	environ := map[string]string{"HEADROOM_BEACON": "on", "DO_NOT_TRACK": "0", "PATH": "p"}
	env := proxy.Env(environ)
	if env["HEADROOM_BEACON"] != "off" || env["DO_NOT_TRACK"] != "1" || env["PATH"] != "p" {
		t.Errorf("the proxy environment = %v", env)
	}
	if environ["HEADROOM_BEACON"] != "on" {
		t.Error("the caller's environment was changed")
	}
}

func TestClaudeGetsTheProxyAndToolSearch(t *testing.T) {
	environ := map[string]string{"PATH": "p"}
	env := proxy.ClaudeEnv(environ, 4321)
	if env["ANTHROPIC_BASE_URL"] != "http://127.0.0.1:4321" {
		t.Errorf("ANTHROPIC_BASE_URL = %q", env["ANTHROPIC_BASE_URL"])
	}
	if env["ENABLE_TOOL_SEARCH"] != "true" || env["PATH"] != "p" {
		t.Errorf("the Claude environment = %v", env)
	}
	if _, set := environ["ANTHROPIC_BASE_URL"]; set {
		t.Error("the caller's environment was changed")
	}
}

func TestCodexGetsTheProxyAsItsOpenAIBaseURL(t *testing.T) {
	environ := map[string]string{"PATH": "p"}
	env, base := proxy.CodexRoute(environ, 4321)
	if env["OPENAI_BASE_URL"] != "http://127.0.0.1:4321/v1" || base != env["OPENAI_BASE_URL"] {
		t.Errorf("OPENAI_BASE_URL = %q, on the command line %q", env["OPENAI_BASE_URL"], base)
	}
	if env["PATH"] != "p" {
		t.Error("the rest of the environment was lost")
	}
	if _, set := environ["OPENAI_BASE_URL"]; set {
		t.Error("the caller's environment was changed")
	}
	env, base = proxy.CodexRoute(environ, 0)
	if _, set := env["OPENAI_BASE_URL"]; set || base != "" {
		t.Errorf("without a proxy Codex got %q", base)
	}
}

func TestOnlyClaudeCodesOwnTrafficGoesThroughTheProxy(t *testing.T) {
	environ := map[string]string{"PATH": "p"}
	for name, c := range map[string]struct {
		host    string
		port    int
		routed  bool
		notices int
	}{
		"Claude Code":               {"claude", 4321, true, 2},
		"Pi, for its Codex workers": {"pi", 4321, false, 2},
		"no proxy":                  {"claude", 0, false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			env, notice := proxy.HostEnv(c.host, environ, c.port)
			if _, routed := env["ANTHROPIC_BASE_URL"]; routed != c.routed {
				t.Errorf("routed = %v, want %v", routed, c.routed)
			}
			if len(notice) != c.notices {
				t.Errorf("notice = %q, want %d lines", notice, c.notices)
			}
		})
	}
}

func TestTheDashboardOfTheRecordedRunningProxyIsOpened(t *testing.T) {
	command, err := proxy.DashboardPlan("headroom", 62103, ready())
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(command, []string{"headroom", "dashboard", "-p", "62103"}) {
		t.Errorf("the command = %v", command)
	}
	if url := proxy.DashboardURL(62103); url != "http://127.0.0.1:62103/dashboard" {
		t.Errorf("the dashboard URL = %q", url)
	}
}

func TestWithoutARunningProxyItSaysToStartJcc(t *testing.T) {
	for name, c := range map[string]struct {
		exe      string
		recorded int
		health   proxy.Health
		hints    []string
	}{
		"headroom is not installed":    {"", 62103, ready(), []string{"headroom not found", "mise install"}},
		"nothing is recorded":          {"headroom", 0, ready(), []string{"no j-cc proxy is recorded", "start JEV_HEADROOM=on j-cc"}},
		"the recorded proxy is gone":   {"headroom", 62103, proxy.Health{}, []string{"not running", "start JEV_HEADROOM=on j-cc"}},
		"another program is listening": {"headroom", 62103, proxy.Health{Service: "other"}, []string{"not running", "start JEV_HEADROOM=on j-cc"}},
	} {
		t.Run(name, func(t *testing.T) {
			command, err := proxy.DashboardPlan(c.exe, c.recorded, c.health)
			if err == nil {
				t.Fatalf("a command was planned: %v", command)
			}
			for _, want := range c.hints {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("err = %v, want it to say %q", err, want)
				}
			}
		})
	}
}

func TestTheBrowserOfEachSystem(t *testing.T) {
	wsl := map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}
	for name, c := range map[string]struct {
		platform string
		environ  map[string]string
		want     string
	}{
		"Windows": {"windows", nil, "rundll32 url.dll,FileProtocolHandler http://x"},
		"macOS":   {"darwin", nil, "open http://x"},
		"Linux":   {"linux", nil, "xdg-open http://x"},
		"WSL":     {"linux", wsl, "explorer.exe http://x"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := strings.Join(proxy.BrowserCommand(c.platform, c.environ, "http://x"), " "); got != c.want {
				t.Errorf("BrowserCommand = %q, want %q", got, c.want)
			}
		})
	}
}

func TestTheDashboardOpensOnlyWhereABrowserCanShow(t *testing.T) {
	for name, c := range map[string]struct {
		platform string
		environ  map[string]string
		want     bool
	}{
		"Windows":              {"windows", nil, true},
		"macOS":                {"darwin", nil, true},
		"WSL":                  {"linux", map[string]string{"WSL_DISTRO_NAME": "Ubuntu"}, true},
		"X11":                  {"linux", map[string]string{"DISPLAY": ":0"}, true},
		"Wayland":              {"linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, true},
		"a headless Linux box": {"linux", nil, false},
		"turned off":           {"darwin", map[string]string{"JEV_HEADROOM_DASHBOARD": "off"}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := proxy.OpensDashboard(c.platform, c.environ); got != c.want {
				t.Errorf("OpensDashboard = %v, want %v", got, c.want)
			}
		})
	}
}
