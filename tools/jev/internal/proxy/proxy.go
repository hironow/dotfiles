// Package proxy decides whether a launch routes through a headroom proxy, and
// what it tells the host, the Codex worker and the dashboard. Values in, values
// out: finding, starting and probing a proxy belong to the shell.
package proxy

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	json "github.com/goccy/go-json"
)

// Host is the only address a proxy is ever reached on.
const Host = "127.0.0.1"

// Service is what a headroom proxy calls itself on /health.
const Service = "headroom-proxy"

// off are the values that turn a switch off.
var off = []string{"0", "off", "false", "no"}

// Disabled says whether the user turned the proxy off for this launch.
func Disabled(environ map[string]string) bool {
	return isOff(environ["JEV_HEADROOM"])
}

// DashboardWanted says whether a new proxy opens its dashboard in a browser.
// The URL is shown either way.
func DashboardWanted(environ map[string]string) bool {
	return !isOff(environ["JEV_HEADROOM_DASHBOARD"])
}

func isOff(value string) bool {
	value = strings.ToLower(strings.TrimSpace(value))
	for _, known := range off {
		if value == known {
			return true
		}
	}
	return false
}

// StateDir is where the record and the proxy's log live. The live verification
// hands a runner its own directory through JEV_HEADROOM_STATE_DIR.
func StateDir(home string, environ map[string]string) string {
	if override := environ["JEV_HEADROOM_STATE_DIR"]; override != "" {
		return override
	}
	return filepath.Join(home, ".cache", "jev")
}

// StatePath is the record of the proxy this machine last started.
func StatePath(home string, environ map[string]string) string {
	return filepath.Join(StateDir(home, environ), "headroom.json")
}

// LogPath is where a started proxy writes its own output.
func LogPath(home string, environ map[string]string) string {
	return filepath.Join(StateDir(home, environ), "headroom-proxy.log")
}

// LockPath is the lock that limits "check, start, record" to one launch at a
// time. The OS releases it when the launch dies.
func LockPath(home string, environ map[string]string) string {
	return filepath.Join(StateDir(home, environ), "headroom.lock")
}

// Record is what a launch writes down so the next one can find the proxy. It is
// only a hint: every launch re-checks /health before it routes anything.
type Record struct {
	Port int `json:"port"`
}

// ReadRecord reads the recorded port, or 0 when there is no usable hint.
func ReadRecord(data []byte) int {
	var record Record
	if err := json.Unmarshal(data, &record); err != nil {
		return 0
	}
	if record.Port <= 0 || record.Port >= 65536 {
		return 0
	}
	return record.Port
}

// WriteRecord is the record's contents. The shell writes it to a temporary file
// in the same directory and renames it, so a concurrent reader never sees half
// a file.
func WriteRecord(port int) []byte {
	data, err := json.Marshal(Record{Port: port})
	if err != nil { // A struct of one int cannot fail to encode.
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
	// Reuse: route through the proxy the record points at.
	Reuse
	// Start: start a proxy of our own, then record it.
	Start
)

// Choose decides what to do, given whether headroom is installed, what the
// record says, and what the recorded port answered. The reason is shown to the
// user when the launch goes direct.
func Choose(exe string, recorded int, health Health) (Action, int, string) {
	switch {
	case exe == "":
		return Direct, 0, "headroom not found; launching without it"
	case recorded > 0 && health.IsHeadroom():
		return Reuse, recorded, ""
	default:
		return Start, 0, ""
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
func Env(environ map[string]string) map[string]string {
	env := copyOf(environ)
	env["HEADROOM_BEACON"] = "off"
	env["DO_NOT_TRACK"] = "1"
	return env
}

// URL is the proxy's address.
func URL(port int) string {
	return "http://" + Host + ":" + strconv.Itoa(port)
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

// CodexEnv routes a Codex worker through the proxy, the way headroom's own
// per-process recipe does, next to the config key on the command line.
func CodexEnv(environ map[string]string, port int) map[string]string {
	env := copyOf(environ)
	env["OPENAI_BASE_URL"] = CodexBaseURL(port)
	return env
}

// DashboardURL is where the proxy shows what it compressed.
func DashboardURL(port int) string {
	return URL(port) + "/dashboard"
}

// DashboardPlan is the command that opens the dashboard of the recorded proxy,
// or the one line to show instead. `headroom dashboard` defaults to port 8787,
// and our proxy runs on a free port, so the port is always passed.
func DashboardPlan(exe string, recorded int, health Health) ([]string, string) {
	switch {
	case recorded <= 0:
		return nil, "no j-cc proxy is recorded: start j-cc, which starts one"
	case !health.IsHeadroom():
		return nil, "the recorded proxy (port " + strconv.Itoa(recorded) + ") is not running: start j-cc again"
	default:
		return []string{exe, "dashboard", "-p", strconv.Itoa(recorded)}, ""
	}
}

// CanOpenBrowser says whether a graphical browser can show here. On a headless
// Linux it cannot, and a terminal browser would take over the launch's own
// terminal.
func CanOpenBrowser(platform string, environ map[string]string) bool {
	if platform != "linux" || environ["WSL_DISTRO_NAME"] != "" {
		return true
	}
	return environ["DISPLAY"] != "" || environ["WAYLAND_DISPLAY"] != ""
}

func copyOf(environ map[string]string) map[string]string {
	env := make(map[string]string, len(environ)+2)
	for name, value := range environ {
		env[name] = value
	}
	return env
}
