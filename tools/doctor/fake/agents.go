package fake

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/port"
)

// AgentCall is one run of an agent's tool.
type AgentCall struct {
	Folder string
	Env    []string
	// Program is the name of the tool, and Args what came after it.
	Program string
	Args    []string
}

func (c AgentCall) String() string { return c.Program + " " + strings.Join(c.Args, " ") }

// Value is a variable of the call's environment.
func (c AgentCall) Value(name string) string {
	for _, pair := range c.Env {
		if value, found := strings.CutPrefix(pair, name+"="); found {
			return value
		}
	}
	return ""
}

// Agents is a machine with only the tools put in. Each does its work in
// memory or in a throwaway home.
type Agents struct {
	mu    sync.Mutex
	tools map[string]func(AgentCall) port.Output
	fails map[string]port.Output
	calls []AgentCall
}

func NewAgents() *Agents {
	return &Agents{tools: map[string]func(AgentCall) port.Output{}, fails: map[string]port.Output{}}
}

// Install puts a tool on PATH. A tool given by its full path is known by its
// last name.
func (a *Agents) Install(name string, tool func(AgentCall) port.Output) { a.tools[name] = tool }

// Fail makes every call with these words fail, until it is told to work.
func (a *Agents) Fail(words, why string) {
	a.fails[words] = port.Output{ExitCode: 1, Stderr: why}
}

// Work takes back a Fail.
func (a *Agents) Work(words string) { delete(a.fails, words) }

func (a *Agents) Look(name string) (string, error) {
	if _, found := a.tools[filepath.Base(name)]; !found {
		return "", fmt.Errorf("%s: not found on PATH", name)
	}
	return filepath.Join("/fake/bin", filepath.Base(name)), nil
}

func (a *Agents) RunIn(ctx context.Context, folder string, env []string, program string, args ...string) (port.Output, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if ctx.Err() != nil {
		return port.Output{}, fmt.Errorf("no answer in time: %w", ctx.Err())
	}
	call := AgentCall{Folder: folder, Env: slices.Clone(env), Program: filepath.Base(program), Args: slices.Clone(args)}
	a.calls = append(a.calls, call)
	if out, fails := a.fails[call.String()]; fails {
		return out, nil
	}
	return a.tools[call.Program](call), nil
}

// Calls are the runs so far, and starts to count again.
func (a *Agents) Calls() []AgentCall {
	calls := a.calls
	a.calls = nil
	return calls
}

// Says is a tool with one answer.
func Says(text string) func(AgentCall) port.Output {
	return func(AgentCall) port.Output { return port.Output{Stdout: text} }
}

// ClaudeCode is Claude Code's command line. Each home has its own
// marketplaces and plugins, by its CLAUDE_CONFIG_DIR; MCP servers go into the
// `.claude.json` there, as the real one writes it.
type ClaudeCode struct {
	// User is the user's home, for a call that names no home.
	User  string
	Homes map[string]*ClaudeHome
	// Versions are what an install brings. Any other plugin gets 1.0.0.
	Versions map[string]string
	// Schemas are the settings of a plugin. Any other has none.
	Schemas map[string]string
	// Copies is the folder with the copy of each marketplace.
	Copies string
}

// ClaudeHome is what one home holds.
type ClaudeHome struct {
	Marketplaces map[string]string // name -> source
	Plugins      map[string]ClaudePlugin
}

// ClaudePlugin is one installed plugin.
type ClaudePlugin struct {
	Version string
	Enabled bool
}

func (c *ClaudeCode) home(call AgentCall) *ClaudeHome {
	name := call.Value("CLAUDE_CONFIG_DIR")
	if c.Homes == nil {
		c.Homes = map[string]*ClaudeHome{}
	}
	if c.Homes[name] == nil {
		c.Homes[name] = &ClaudeHome{Marketplaces: map[string]string{}, Plugins: map[string]ClaudePlugin{}}
	}
	return c.Homes[name]
}

// marketplaceName is the name a marketplace gives itself: here, the last part
// of its repository or the folder of its file.
func marketplaceName(source string) string {
	if strings.HasSuffix(source, ".json") {
		return filepath.Base(filepath.Dir(filepath.Dir(source)))
	}
	repo, _, _ := strings.Cut(source, "#")
	return repo[strings.LastIndex(repo, "/")+1:]
}

// Run is one call of `claude`.
func (c *ClaudeCode) Run(call AgentCall) port.Output {
	home := c.home(call)
	words := strings.TrimSuffix(strings.Join(call.Args, " "), " --scope user")
	verb, name := words[:strings.LastIndex(words, " ")], words[strings.LastIndex(words, " ")+1:]
	refuse := func(why string) port.Output { return port.Output{ExitCode: 1, Stderr: why} }
	installed, there := home.Plugins[name]
	switch verb {
	case "plugin marketplace list":
		return port.Output{Stdout: home.marketplaces(c.Copies)}
	case "plugin list":
		return port.Output{Stdout: home.plugins()}
	case "plugin marketplace add":
		if _, there := home.Marketplaces[marketplaceName(name)]; there {
			return refuse("this marketplace is already there")
		}
		home.Marketplaces[marketplaceName(name)] = name
	case "plugin marketplace remove":
		delete(home.Marketplaces, name)
		for plugin := range home.Plugins {
			if strings.HasSuffix(plugin, "@"+name) {
				delete(home.Plugins, plugin)
			}
		}
	case "plugin install":
		if _, there := home.Marketplaces[name[strings.LastIndex(name, "@")+1:]]; !there {
			return refuse("no such marketplace")
		}
		version := c.Versions[name]
		if version == "" {
			version = "1.0.0"
		}
		home.Plugins[name] = ClaudePlugin{Version: version, Enabled: true}
	case "plugin uninstall":
		delete(home.Plugins, name)
	case "plugin enable", "plugin disable":
		if !there {
			return refuse("no such plugin")
		}
		home.Plugins[name] = ClaudePlugin{Version: installed.Version, Enabled: verb == "plugin enable"}
	default:
		if len(call.Args) == 4 && call.Args[1] == "configure" {
			schema := c.Schemas[call.Args[2]]
			if schema == "" {
				schema = "{}"
			}
			return port.Output{Stdout: `{"schema": ` + schema + `}`}
		}
		folder := call.Value("CLAUDE_CONFIG_DIR")
		if folder == "" {
			folder = c.User
		}
		return registerMcp(call, filepath.Join(folder, ".claude.json"))
	}
	return port.Output{}
}

func (h *ClaudeHome) marketplaces(copies string) string {
	listed := []map[string]string{}
	for name, source := range h.Marketplaces {
		if strings.HasSuffix(source, ".json") {
			listed = append(listed, map[string]string{"name": name, "source": "file", "path": source})
			continue
		}
		repo, ref, _ := strings.Cut(source, "#")
		listed = append(listed, map[string]string{"name": name, "source": "github", "repo": repo, "ref": ref, "installLocation": filepath.Join(copies, name)})
	}
	text, _ := json.Marshal(listed)
	return string(text)
}

func (h *ClaudeHome) plugins() string {
	listed := []map[string]any{}
	for id, plugin := range h.Plugins {
		listed = append(listed, map[string]any{
			"id": id, "scope": "user", "version": plugin.Version, "enabled": plugin.Enabled, "lastUpdated": "monday",
		})
	}
	text, _ := json.Marshal(listed)
	return string(text)
}

// registerMcp is `mcp add` and `mcp remove` on a JSON registry.
func registerMcp(call AgentCall, file string) port.Output {
	registry := struct {
		Servers map[string]map[string]any `json:"mcpServers"`
	}{Servers: map[string]map[string]any{}}
	if text, err := os.ReadFile(file); err == nil {
		if err := json.Unmarshal(text, &registry); err != nil {
			return port.Output{ExitCode: 1, Stderr: err.Error()}
		}
	}
	args := call.Args[2:]
	if call.Args[1] == "remove" {
		delete(registry.Servers, args[0])
	} else {
		name, server := mcpServer(args)
		if _, there := registry.Servers[name]; there {
			return port.Output{ExitCode: 1, Stderr: name + " is already there"}
		}
		registry.Servers[name] = server
	}
	text, err := json.Marshal(registry)
	if err == nil {
		err = os.WriteFile(file, text, 0o600)
	}
	if err != nil {
		return port.Output{ExitCode: 1, Stderr: err.Error()}
	}
	return port.Output{}
}

// mcpServer reads what `mcp add` was given: a URL, or a command after `--`.
func mcpServer(args []string) (string, map[string]any) {
	var plain []string
	env := map[string]string{}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--scope", "--transport", "--url":
			if i++; args[i-1] == "--url" {
				plain = append(plain, args[i])
			}
		case "--env":
			i++
			name, value, _ := strings.Cut(args[i], "=")
			env[name] = value
		case "--":
			return plain[0], map[string]any{"type": "stdio", "command": args[i+1], "args": args[i+2:], "env": env}
		default:
			plain = append(plain, args[i])
		}
	}
	return plain[0], map[string]any{"url": plain[1], "serverUrl": plain[1]}
}

// Registry is an agent that only keeps MCP servers, in a JSON file.
func Registry(file string) func(AgentCall) port.Output {
	return func(call AgentCall) port.Output { return registerMcp(call, file) }
}
