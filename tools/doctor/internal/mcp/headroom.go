package mcp

import (
	"slices"
	"strings"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
)

const headroom = "headroom"

// headroomCommand starts the server. It goes through mise: a full path breaks
// with the next version, and a bare `headroom` needs the PATH of whatever
// started Claude Code.
func headroomCommand() []string { return []string{"mise", "x", "--", headroom, "mcp", "serve"} }

// headroomEgress are both switches of its telemetry. The beacon sends unless
// it is told not to, and DO_NOT_TRACK overrides it. They stand in the
// registration, because Claude Code starts the server itself.
func headroomEgress() []string { return []string{"DO_NOT_TRACK=1", "HEADROOM_BEACON=off"} }

// HeadroomSteps register headroom's server in a Claude home, from the text of
// its registry.
func HeadroomSteps(text []byte) ([]reconcile.Step, error) {
	add := slices.Concat([]string{Claude, "mcp", "add", headroom, "--scope", "user"}, switches(), []string{"--"}, headroomCommand())
	missing := []reconcile.Step{{Thing: headroom, Why: "no headroom MCP server", Commands: [][]string{add}}}
	if text == nil {
		return missing, nil
	}
	servers, err := jsonServers(text)
	if err != nil {
		return nil, err
	}
	raw, found := servers[headroom]
	if !found {
		return missing, nil
	}
	var server struct {
		Command string            `json:"command"`
		Args    []string          `json:"args"`
		Env     map[string]string `json:"env"`
	}
	if json.Unmarshal(raw, &server) != nil {
		return nil, unreadable()
	}
	why := ""
	var lacks []string
	for _, pair := range headroomEgress() {
		if name, value, _ := strings.Cut(pair, "="); server.Env[name] != value {
			lacks = append(lacks, pair)
		}
	}
	runs := append([]string{server.Command}, server.Args...)
	switch {
	case !slices.Equal(runs, headroomCommand()):
		why = "headroom runs " + strings.Join(runs, " ")
	case lacks != nil:
		why = "headroom's env lacks " + strings.Join(lacks, ", ")
	default:
		return nil, nil
	}
	// `mcp add` refuses a name that is there; left alone, the old one would
	// keep its egress.
	return []reconcile.Step{{
		Thing: headroom, Why: why, Replaces: true,
		Commands: [][]string{{Claude, "mcp", "remove", headroom, "--scope", "user"}, add},
	}}, nil
}

func switches() []string {
	var words []string
	for _, pair := range headroomEgress() {
		words = append(words, "--env", pair)
	}
	return words
}
