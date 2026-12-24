package proxy_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

func ready() proxy.Health { return proxy.Health{Service: "headroom-proxy", Ready: true} }

func TestTheProxyCanBeTurnedOff(t *testing.T) {
	for _, value := range []string{"0", "off", "false", "no", "OFF", " off "} {
		if !proxy.Disabled(map[string]string{"JEV_HEADROOM": value}) {
			t.Errorf("JEV_HEADROOM=%q left the proxy on", value)
		}
	}
	for _, environ := range []map[string]string{nil, {"JEV_HEADROOM": "1"}, {"JEV_HEADROOM": "on"}} {
		if proxy.Disabled(environ) {
			t.Errorf("%v turned the proxy off", environ)
		}
	}
}

func TestTheRecordIsOnlyAHint(t *testing.T) {
	for name, c := range map[string]struct {
		data string
		want int
	}{
		"nothing":                     {"", 0},
		"not JSON":                    {"not json", 0},
		"a port that is not a number": {`{"port": "x"}`, 0},
		"a port out of range":         {`{"port": 70000}`, 0},
		"no port at all":              {`{}`, 0},
		"a negative port":             {`{"port": -1}`, 0},
		"a recorded port":             {`{"port": 4321}`, 4321},
	} {
		t.Run(name, func(t *testing.T) {
			if got := proxy.ReadRecord([]byte(c.data)).Port; got != c.want {
				t.Errorf("ReadRecord = %d, want %d", got, c.want)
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
		"written a moment ago":    {proxy.ReadRecord(proxy.WriteRecord(4321, at)), at.Add(time.Second), true},
		"exactly at the limit":    {proxy.ReadRecord(proxy.WriteRecord(4321, at)), at.Add(limit), true},
		"one second over":         {proxy.ReadRecord(proxy.WriteRecord(4321, at)), at.Add(limit + time.Second), false},
		"a record with no moment": {proxy.Record{Port: 4321}, at, false},
		"a moment we cannot read": {proxy.Record{Port: 4321, Started: "yesterday"}, at, false},
		"no port":                 {proxy.Record{Started: at.Format(time.RFC3339)}, at, false},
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
		// The gap the model found: a proxy killed while it was still starting.
		// The next launch waits for that port instead of leaving it lost.
		"a young record that does not answer yet": {"headroom", young, proxy.Health{}, proxy.Wait, 4321},
		"an old record that does not answer":      {"headroom", old, proxy.Health{}, proxy.Start, 0},
		"an old record holding something else": {
			"headroom", old, proxy.Health{Service: "other", Ready: true}, proxy.Start, 0,
		},
	} {
		t.Run(name, func(t *testing.T) {
			action, port, reason := proxy.Choose(c.exe, c.record, c.health, at, limit)
			if action != c.want || port != c.port {
				t.Errorf("Choose = (%v, %d), want (%v, %d)", action, port, c.want, c.port)
			}
			if (action == proxy.Direct || action == proxy.Wait) != (reason != "") {
				t.Errorf("going direct or waiting must come with a reason, got %q", reason)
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
	env := proxy.CodexEnv(map[string]string{"PATH": "p"}, 4321)
	if env["OPENAI_BASE_URL"] != "http://127.0.0.1:4321/v1" {
		t.Errorf("OPENAI_BASE_URL = %q", env["OPENAI_BASE_URL"])
	}
	if env["PATH"] != "p" {
		t.Error("the rest of the environment was lost")
	}
}

func TestTheDashboardOfTheRecordedRunningProxyIsOpened(t *testing.T) {
	command, hint := proxy.DashboardPlan("headroom", 62103, ready())
	if hint != "" {
		t.Fatalf("hint = %q", hint)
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
		recorded int
		health   proxy.Health
		hint     string
	}{
		"nothing is recorded":          {0, proxy.Health{}, "no j-cc proxy is recorded"},
		"the recorded proxy is gone":   {62103, proxy.Health{}, "not running"},
		"another program is listening": {62103, proxy.Health{Service: "other"}, "not running"},
	} {
		t.Run(name, func(t *testing.T) {
			command, hint := proxy.DashboardPlan("headroom", c.recorded, c.health)
			if command != nil {
				t.Fatalf("a command was planned: %v", command)
			}
			if !strings.Contains(hint, c.hint) || !strings.Contains(hint, "j-cc") {
				t.Errorf("hint = %q, want it to mention %q and j-cc", hint, c.hint)
			}
		})
	}
}

func TestABrowserIsTriedOnlyWhereOneCanShow(t *testing.T) {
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
	} {
		t.Run(name, func(t *testing.T) {
			if got := proxy.CanOpenBrowser(c.platform, c.environ); got != c.want {
				t.Errorf("CanOpenBrowser = %v, want %v", got, c.want)
			}
		})
	}
}

func TestOpeningTheDashboardCanBeTurnedOff(t *testing.T) {
	if proxy.DashboardWanted(map[string]string{"JEV_HEADROOM_DASHBOARD": "off"}) {
		t.Error("the dashboard was opened although it is turned off")
	}
	if !proxy.DashboardWanted(nil) {
		t.Error("the dashboard is not opened by default")
	}
}

func TestTheStateDirCanBePointedElsewhere(t *testing.T) {
	home := filepath.Join("C:", "home")
	environ := map[string]string{"JEV_HEADROOM_STATE_DIR": filepath.Join("C:", "run", "jev")}
	for name, path := range map[string]string{
		"the record": proxy.StatePath(home, environ),
		"the log":    proxy.LogPath(home, environ),
		"the lock":   proxy.LockPath(home, environ),
	} {
		if filepath.Dir(path) != environ["JEV_HEADROOM_STATE_DIR"] {
			t.Errorf("%s went to %q", name, path)
		}
	}
	if dir := proxy.StateDir(home, nil); dir != filepath.Join(home, ".cache", "jev") {
		t.Errorf("the default directory = %q", dir)
	}
	// The three live side by side, and each has its own name.
	names := map[string]bool{}
	for _, path := range []string{proxy.StatePath(home, nil), proxy.LogPath(home, nil), proxy.LockPath(home, nil)} {
		names[filepath.Base(path)] = true
	}
	if len(names) != 3 {
		t.Errorf("the record, the log and the lock share a name: %v", names)
	}
}
