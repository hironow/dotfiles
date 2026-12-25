// Package mcp holds which MCP servers every agent should have (ADR-0087), and
// headroom's, which every Claude home has with its egress switched off.
//
// A registry is read from the agent's own file, because not every agent can
// list it as JSON, and it is changed only through the agent's command line:
// that owns the file, and a running session writes it too. The package is
// pure: values in, values out.
package mcp

import (
	"errors"
	"path"

	"github.com/BurntSushi/toml"
	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/plugins"
)

// Agents that keep a registry.
const (
	Claude      = "claude"
	Codex       = "codex"
	Pi          = "pi"
	Antigravity = "antigravity"
)

// Kinds are the agents, in the order in which they are visited.
func Kinds() []string { return []string{Claude, Codex, Pi, Antigravity} }

// Executables are the names of an agent's program, best first.
func Executables(kind string) []string {
	if kind == Antigravity {
		return plugins.AntigravityNames()
	}
	return []string{kind}
}

// Place is one registry.
type Place struct {
	Kind string
	// Label is how lines name it: "codex", or "claude ~/.claude-work".
	Label string
	// Home is the config folder of a Claude home. A plain `claude` has none.
	Home string
	// File is where the agent keeps the registry.
	File string
	// Optional says that there is nothing to visit before the file exists.
	Optional bool
}

// Environment is what the agent of this place gets.
func (p Place) Environment(environment []string) []string {
	switch {
	case p.Home != "":
		return homes.ClaudeAt(environment, p.Home)
	case p.Kind == Claude:
		return homes.PlainClaude(environment)
	}
	return environment
}

// Folder is where the agent of this place runs. For `claude` the settings of
// that folder count too, so it runs in the home itself and in no project.
func (p Place) Folder(user string) string {
	if p.Home != "" {
		return p.Home
	}
	return user
}

// ClaudeHomes are the registries of the Claude homes below the user's home.
func ClaudeHomes(user string, folders []string) []Place {
	var places []Place
	for _, folder := range folders {
		home := path.Join(user, folder)
		places = append(places, Place{Kind: Claude, Label: "claude ~/" + folder, Home: home, File: home + "/.claude.json"})
	}
	return places
}

// Places are all registries: a plain `claude`, which keeps its own apart from
// every home's, the Claude homes, and the other agents.
func Places(user string, claudeHomes, environment []string) []Place {
	codex := homes.Value(environment, "CODEX_HOME")
	if codex == "" {
		codex = path.Join(user, ".codex")
	}
	places := []Place{{Kind: Claude, Label: "claude ~", File: path.Join(user, ".claude.json"), Optional: true}}
	places = append(places, ClaudeHomes(user, claudeHomes)...)
	return append(places,
		Place{Kind: Codex, Label: Codex, File: codex + "/config.toml"},
		Place{Kind: Pi, Label: Pi, File: homes.PiAgent(environment, user) + "/mcp.json"},
		Place{Kind: Antigravity, Label: Antigravity, File: path.Join(user, ".gemini/config/mcp_config.json")},
	)
}

// Registry is what an agent has: each server's name and its URL, which is
// empty for a server that is a program.
type Registry map[string]string

func unreadable() error { return errors.New("could not read the MCP registry") }

// ReadRegistry reads an agent's file. No text is an agent that never stored a
// server; a text that cannot be read is an error, never an empty registry.
func ReadRegistry(kind string, text []byte) (Registry, error) {
	registry := Registry{}
	if text == nil {
		return registry, nil
	}
	if kind == Codex {
		var file struct {
			Servers map[string]struct {
				URL string `toml:"url"`
			} `toml:"mcp_servers"`
		}
		if err := toml.Unmarshal(text, &file); err != nil {
			return nil, unreadable()
		}
		for name, server := range file.Servers {
			registry[name] = server.URL
		}
		return registry, nil
	}
	servers, err := jsonServers(text)
	if err != nil {
		return nil, err
	}
	for name, raw := range servers {
		var server struct {
			URL       string `json:"url"`
			ServerURL string `json:"serverUrl"`
		}
		if json.Unmarshal(raw, &server) != nil {
			return nil, unreadable()
		}
		registry[name] = server.URL
		if kind == Antigravity {
			registry[name] = server.ServerURL
		}
	}
	return registry, nil
}

func jsonServers(text []byte) (map[string]json.RawMessage, error) {
	var file *struct {
		Servers map[string]json.RawMessage `json:"mcpServers"`
	}
	if json.Unmarshal(text, &file) != nil || file == nil {
		return nil, unreadable()
	}
	return file.Servers, nil
}
