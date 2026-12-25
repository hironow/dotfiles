package mcp_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/mcp"
)

const (
	registered = `{"mcpServers": {"headroom": {"type": "stdio", "command": "mise", "args": ["x", "--", "headroom", "mcp", "serve"], "env": {"HEADROOM_BEACON": "off", "DO_NOT_TRACK": "1"}}}}`
	add        = "claude mcp add headroom --scope user --env DO_NOT_TRACK=1 --env HEADROOM_BEACON=off -- mise x -- headroom mcp serve"
	remove     = "claude mcp remove headroom --scope user; "
)

func TestHeadroomIsRegisteredWithItsEgressSwitchedOff(t *testing.T) {
	edit := func(old, text string) string { return strings.Replace(registered, old, text, 1) }
	for name, one := range map[string]struct {
		text string
		want []string
	}{
		"right":          {registered, nil},
		"no server":      {`{"mcpServers": {"other": {}}}`, []string{"no headroom MCP server: " + add}},
		"no servers":     {`{}`, []string{"no headroom MCP server: " + add}},
		"another value":  {edit(`"off"`, `"on"`), []string{"headroom's env lacks HEADROOM_BEACON=off: " + remove + add}},
		"no environment": {edit(`"env"`, `"x"`), []string{"headroom's env lacks DO_NOT_TRACK=1, HEADROOM_BEACON=off: " + remove + add}},
		"a full path":    {edit(`"mise"`, `"/bin/mise"`), []string{"headroom runs /bin/mise x -- headroom mcp serve: " + remove + add}},
		"other words":    {edit(`"serve"`, `"proxy"`), []string{"headroom runs mise x -- headroom mcp proxy: " + remove + add}},
	} {
		steps, err := mcp.HeadroomSteps([]byte(one.text))
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
		wantSteps(t, name, steps, one.want...)
	}
	steps, err := mcp.HeadroomSteps(nil)
	if err != nil {
		t.Error(err)
	}
	wantSteps(t, "a home that never started", steps, "no headroom MCP server: "+add)
	for _, text := range []string{"", "{", "null", `{"mcpServers": 1}`, `{"mcpServers": {"headroom": 1}}`} {
		if steps, err := mcp.HeadroomSteps([]byte(text)); err == nil {
			t.Errorf("%q gives %+v", text, steps)
		}
	}
}
