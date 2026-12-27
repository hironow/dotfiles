// Package proxy decides whether a launch routes through a headroom proxy, and
// what it tells the host, the Codex worker and the dashboard. Values in, values
// out: finding, starting and probing a proxy belong to the shell.
package proxy

import (
	"errors"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
)

// Host is the only address a proxy is ever reached on.
const Host = "127.0.0.1"

// Service is what a headroom proxy calls itself on /health.
const Service = "headroom-proxy"

// The files of the proxy, side by side in one folder: the record of the proxy
// this machine last started, what that proxy writes, and the lock that limits
// "check, start, record" to one launch at a time.
const (
	RecordFile = "headroom.json"
	LogFile    = "headroom-proxy.log"
	LockFile   = "headroom.lock"
)

// Asked says whether this launch asks for the proxy. A launch that says nothing,
// or something else, goes direct (ADR-0108).
func Asked(environ map[string]string) bool {
	return slices.Contains([]string{"1", "on", "true", "yes"}, normalized(environ["JEV_HEADROOM"]))
}

// OpensDashboard says whether a new proxy opens its dashboard in a browser: it
// was not turned off, and a browser can show here. The URL is shown either way.
func OpensDashboard(platform string, environ map[string]string) bool {
	return !isOff(environ["JEV_HEADROOM_DASHBOARD"]) && canOpenBrowser(platform, environ)
}

// isOff says whether a switch holds one of the values that turn it off.
func isOff(value string) bool {
	return slices.Contains([]string{"0", "off", "false", "no"}, normalized(value))
}

// normalized is a switch's value without its case and the space around it.
func normalized(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

// Record is what a launch writes down so the next one can find the proxy: the
// port, and the moment it started waiting for that port to come up. It is only
// a hint about the port: every launch re-checks /health before it routes
// anything. The moment is what tells a later launch whether a port that does
// not answer yet is still worth waiting for, or is dead.
type Record struct {
	Port int `json:"port"`
	// Started is RFC 3339. An empty or unreadable value reads as "long ago",
	// so an old record from before this field never makes a launch wait.
	Started string `json:"started,omitempty"`
}

// ReadRecord reads the record, or the zero value when there is no usable hint.
func ReadRecord(data []byte) Record {
	var record Record
	if err := json.Unmarshal(data, &record); err != nil {
		return Record{}
	}
	if record.Port <= 0 || record.Port >= 65536 {
		return Record{}
	}
	return record
}

// Fresh says whether the record is younger than the limit: the proxy it names
// may still be starting up. A record without a readable moment is never fresh,
// and neither is one from the future: a clock that was put back would make
// every launch wait until it has caught up again.
func (r Record) Fresh(now time.Time, limit time.Duration) bool {
	started := r.started()
	return r.Port > 0 && !started.After(now) && !now.After(started.Add(limit))
}

// started is the recorded moment. One that cannot be read is the zero time,
// which every limit has long passed.
func (r Record) started() time.Time {
	at, err := time.Parse(time.RFC3339, r.Started)
	if err != nil {
		return time.Time{}
	}
	return at
}

// WriteRecord is the record's contents. The shell writes it to a temporary file
// in the same directory and renames it, so a concurrent reader never sees half
// a file.
func WriteRecord(port int, started time.Time) []byte {
	data, err := json.Marshal(Record{Port: port, Started: started.Format(time.RFC3339)})
	if err != nil { // A struct of an int and a string cannot fail to encode.
		return []byte(`{"port":0}`)
	}
	return data
}

// Health is what /health answered.
type Health struct {
	Service string `json:"service"`
	Ready   bool   `json:"ready"`
	// Answered says something replied at all, and Keys are the fields it
	// replied with. The doctor tells "nothing is there" from "something is
	// there that is not a ready proxy" by these two.
	Answered bool     `json:"-"`
	Keys     []string `json:"-"`
}

// IsHeadroom says whether the answer came from a proxy that is ready to serve.
// Anything else on the recorded port is left alone.
func (h Health) IsHeadroom() bool {
	return h.Service == Service && h.Ready
}

// ReadHealth reads an answer to /health. An answer that is not a usable object
// is read as "not a ready proxy".
func ReadHealth(data []byte) Health {
	var health Health
	if err := json.Unmarshal(data, &health); err != nil {
		return Health{Answered: true}
	}
	health.Answered = true
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err == nil {
		health.Keys = make([]string, 0, len(fields))
		for name := range fields {
			health.Keys = append(health.Keys, name)
		}
		sort.Strings(health.Keys)
	}
	return health
}

// Action is what a launch does about the proxy.
type Action int

const (
	// Direct: run without a proxy. The launch itself never stops for this.
	Direct Action = iota
	// Reuse: route through the proxy the record points at. Any number of
	// launches may do this at once.
	Reuse
	// Start: start a proxy of our own, then record it.
	Start
	// Wait: the recorded port does not answer yet, but the record is younger
	// than the limit, so a proxy may still be coming up there. Wait for that
	// port instead of starting a second proxy nobody would ever find. This is
	// the common case: Ctrl-C while a proxy was starting, then j-cc again.
	Wait
)

// Plan is one answer about the proxy: what to do, the port it is about, how
// long to wait for that port, and what to tell the user.
type Plan struct {
	Action Action
	Port   int
	Until  time.Time
	Notice []string
}

// NeedsLock says whether the plan may end in starting a proxy. Only then does
// it matter that one launch at a time does it.
func (p Plan) NeedsLock() bool {
	return p.Action == Start || p.Action == Wait
}

// Choose decides what to do, given whether headroom is installed, what the
// record says, what the recorded port answered, and how old the record is.
func Choose(exe string, record Record, health Health, now time.Time, limit time.Duration) Plan {
	switch {
	case exe == "":
		return Plan{Action: Direct, Notice: []string{"Jev: headroom not found; launching without it"}}
	case record.Port > 0 && health.IsHeadroom():
		return Plan{Action: Reuse, Port: record.Port}
	case record.Fresh(now, limit):
		return Plan{Action: Wait, Port: record.Port, Until: record.started().Add(limit), Notice: []string{
			fmt.Sprintf("Jev: a headroom proxy is still starting on port %d; waiting for it", record.Port),
		}}
	default:
		return Plan{Action: Start}
	}
}

// Progress is where a starting proxy is.
type Progress int

const (
	// Starting: nothing answers yet, and it is worth asking again.
	Starting Progress = iota
	// Ready: the proxy answered.
	Ready
	// GivenUp: the proxy is gone, or its time is up.
	GivenUp
)

// Look reads one look at a starting proxy. A proxy that answers is ready even
// when its time is up: another launch may have found it through the record
// already, so it must not be stopped.
func Look(health Health, alive bool, now, until time.Time) Progress {
	switch {
	case health.IsHeadroom():
		return Ready
	case !alive || !now.Before(until):
		return GivenUp
	default:
		return Starting
	}
}

// Command starts a proxy on one port.
func Command(exe string, port int) []string {
	return []string{exe, "proxy", "--host", Host, "--port", strconv.Itoa(port)}
}

// Env is the proxy's own environment. The beacon runs in the proxy process,
// which reads neither Claude Code's settings nor an interactive shell's
// environment, so both switches are set here: HEADROOM_BEACON is headroom's
// own, DO_NOT_TRACK the cross-vendor opt-out it also honours. They are forced,
// not defaulted: an inherited "on" from a stale environment must not win.
//
// The Jev key is taken out: the proxy never reads it, and it outlives the
// launch that started it.
func Env(environ map[string]string) map[string]string {
	env := keyfile.Without(environ)
	env["HEADROOM_BEACON"] = "off"
	env["DO_NOT_TRACK"] = "1"
	return env
}

// URL is the proxy's address.
func URL(port int) string {
	return "http://" + Host + ":" + strconv.Itoa(port)
}

// HostEnv is the environment of a host that starts next to this proxy, and
// what to tell the user about it. Port 0 is no proxy. Only Claude Code's own
// traffic goes through it: Pi's stays direct, and the proxy is readied there
// for its Codex workers.
func HostEnv(host string, environ map[string]string, port int) (map[string]string, []string) {
	if port == 0 {
		return environ, nil
	}
	notice := []string{"Headroom: " + URL(port), "Headroom dashboard: " + DashboardURL(port)}
	if host != "claude" {
		return environ, notice
	}
	return ClaudeEnv(environ, port), notice
}

// ClaudeEnv points one Claude Code process at the proxy. ANTHROPIC_BASE_URL
// turns Remote Control off, so a plain `claude` stays direct. Claude Code also
// turns MCP tool search off behind a base URL that is not first-party.
func ClaudeEnv(environ map[string]string, port int) map[string]string {
	env := copyOf(environ)
	env["ANTHROPIC_BASE_URL"] = URL(port)
	env["ENABLE_TOOL_SEARCH"] = "true"
	return env
}

// CodexBaseURL is the proxy's OpenAI-shaped address.
func CodexBaseURL(port int) string {
	return URL(port) + "/v1"
}

// CodexRoute is a Codex worker's environment and the base URL for its command
// line, the way headroom's own per-process recipe sets both. Port 0 is no
// proxy: the environment stays as it is, and there is no base URL.
func CodexRoute(environ map[string]string, port int) (map[string]string, string) {
	if port == 0 {
		return environ, ""
	}
	env := copyOf(environ)
	env["OPENAI_BASE_URL"] = CodexBaseURL(port)
	return env, CodexBaseURL(port)
}

// DashboardURL is where the proxy shows what it compressed.
func DashboardURL(port int) string {
	return URL(port) + "/dashboard"
}

// DashboardPlan is the command that opens the dashboard of the recorded proxy.
// The error is the one line to show instead. `headroom dashboard` defaults to port 8787,
// and our proxy runs on a free port, so the port is always passed.
func DashboardPlan(exe string, recorded int, health Health) ([]string, error) {
	switch {
	case exe == "":
		return nil, errors.New("headroom not found: mise install")
	case recorded == 0:
		return nil, errors.New("no j-cc proxy is recorded: start JEV_HEADROOM=on j-cc, which starts one")
	case !health.IsHeadroom():
		return nil, fmt.Errorf("the recorded proxy (port %d) is not running: start JEV_HEADROOM=on j-cc", recorded)
	default:
		return []string{exe, "dashboard", "-p", strconv.Itoa(recorded)}, nil
	}
}

// canOpenBrowser says whether a graphical browser can show here. On a headless
// Linux it cannot, and a terminal browser would take over the launch's own
// terminal.
func canOpenBrowser(platform string, environ map[string]string) bool {
	if platform != "linux" || environ["WSL_DISTRO_NAME"] != "" {
		return true
	}
	return environ["DISPLAY"] != "" || environ["WAYLAND_DISPLAY"] != ""
}

// BrowserCommand is the command that shows a URL on this system.
func BrowserCommand(platform string, environ map[string]string, url string) []string {
	switch {
	case environ["WSL_DISTRO_NAME"] != "":
		// In WSL the browser is Windows': explorer.exe opens a URL there.
		return []string{"explorer.exe", url}
	case platform == "windows":
		return []string{"rundll32", "url.dll,FileProtocolHandler", url}
	case platform == "darwin":
		return []string{"open", url}
	default:
		return []string{"xdg-open", url}
	}
}

func copyOf(environ map[string]string) map[string]string {
	env := make(map[string]string, len(environ)+2)
	for name, value := range environ {
		env[name] = value
	}
	return env
}
