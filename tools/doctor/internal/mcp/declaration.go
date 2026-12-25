package mcp

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
)

// Declaration names the servers, below the checkout.
const Declaration = "dump/harness/mcp-servers.json"

// Declared are the servers every agent should have.
type Declared struct {
	// Servers need no secret: a run registers them.
	Servers map[string]Server `json:"servers"`
	// Guided servers need one: a person sets them up, and the secret never
	// passes through dotfiles.
	Guided map[string]Guided `json:"guided"`
}

// Server is a remote server that a run registers.
type Server struct {
	URL string `json:"url"`
	// ClaudePlugin already registers the server in Claude Code under the
	// same name, so Claude is left to the plugin.
	ClaudePlugin string `json:"claude_plugin"`
	// SignIn needs a browser. `codex mcp add` starts that at once and waits
	// for it, so a run does not add the server to Codex.
	SignIn bool `json:"sign_in"`
}

// Guided is a server that a person sets up.
type Guided struct {
	URL    string `json:"url"`
	Header string `json:"header"`
	Env    string `json:"env"`
	Setup  string `json:"setup"`
	// Steps come once, before any agent's `mcp add`.
	Steps []string `json:"steps"`
}

// Parse reads the declaration. A key it does not know is an error: it may be
// the misspelled one that says a server needs a sign-in.
func Parse(raw []byte) (Declared, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var declared Declared
	if err := decoder.Decode(&declared); err != nil {
		return Declared{}, err
	}
	if len(declared.Servers) == 0 {
		return Declared{}, errors.New("it needs servers")
	}
	for _, name := range slices.Sorted(maps.Keys(declared.Servers)) {
		if !strings.HasPrefix(declared.Servers[name].URL, "https://") {
			return Declared{}, fmt.Errorf("%s needs an https URL", name)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(declared.Guided)) {
		if guided := declared.Guided[name]; !strings.HasPrefix(guided.URL, "https://") || guided.Header == "" || guided.Env == "" || guided.Setup == "" {
			return Declared{}, fmt.Errorf("%s needs an https URL, a header, an env and a setup", name)
		}
	}
	return declared, nil
}

// names are those of the servers that a run registers with an agent.
func (d Declared) names(kind string) []string {
	var names []string
	for _, name := range slices.Sorted(maps.Keys(d.Servers)) {
		server := d.Servers[name]
		plugged := kind == Claude && server.ClaudePlugin != ""
		waits := kind == Codex && server.SignIn
		if !plugged && !waits {
			names = append(names, name)
		}
	}
	return names
}

func missing(name string) string { return name + " is missing" }

func moved(name string) string { return name + " is at another URL" }

// Steps register the declared servers with an agent. A server that nobody
// declared is a person's own and is left alone.
func (d Declared) Steps(kind string, registry Registry) []reconcile.Step {
	var steps []reconcile.Step
	for _, name := range d.names(kind) {
		add := addition(kind, name, d.Servers[name].URL)
		url, found := registry[name]
		switch {
		case !found:
			steps = append(steps, reconcile.Step{Thing: name, Why: missing(name), Commands: [][]string{add}})
		case url != d.Servers[name].URL:
			// Claude Code's `mcp add` fails on a name it holds.
			steps = append(steps, reconcile.Step{Thing: name, Why: moved(name), Replaces: true, Commands: [][]string{removal(kind, name), add}})
		}
	}
	return steps
}

func addition(kind, name, url string) []string {
	switch kind {
	case Claude:
		return []string{kind, "mcp", "add", "--scope", "user", "--transport", "http", name, url}
	case Antigravity:
		return []string{kind, "mcp", "add", name, url} // it knows an http URL itself
	default:
		return []string{kind, "mcp", "add", name, "--url", url}
	}
}

func removal(kind, name string) []string {
	remove := []string{kind, "mcp", "remove", name}
	if kind == Claude {
		remove = append(remove, "--scope", "user")
	}
	return remove
}

// SignIns say what a person does after a run added a server that needs a
// sign-in. fixed is what the run put right in that place.
func (d Declared) SignIns(kind string, fixed []string) []string {
	var notes []string
	for _, name := range d.names(kind) {
		if !d.Servers[name].SignIn || (!slices.Contains(fixed, missing(name)) && !slices.Contains(fixed, moved(name))) {
			continue
		}
		switch kind {
		case Pi:
			notes = append(notes, name+": sign in once: pi mcp login "+name)
		case Antigravity:
			notes = append(notes, name+": sign in once, when Antigravity asks")
		}
	}
	return notes
}

// Held is what one place has. No registry is one that could not be read, and
// says nothing about what is missing.
type Held struct {
	Place    Place
	Registry Registry
}

// Guidance says what is left to a person: in every place a server that needs
// a secret, and in Codex one that needs a sign-in.
func (d Declared) Guidance(held []Held) []string {
	var notes []string
	for _, name := range slices.Sorted(maps.Keys(d.Servers)) {
		if d.Servers[name].SignIn && slices.ContainsFunc(held, func(h Held) bool { return h.Place.Kind == Codex && h.lacks(name) }) {
			notes = append(notes, fmt.Sprintf("%s for codex: codex mcp add %s --url %s (it signs in through the browser)",
				name, name, d.Servers[name].URL))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(d.Guided)) {
		guided := d.Guided[name]
		var how []string
		for _, h := range held {
			if h.lacks(name) {
				how = append(how, fmt.Sprintf("%s for %s: %s", name, h.Place.Label, guided.how(h.Place, name)))
			}
		}
		if how == nil {
			continue
		}
		notes = append(notes, fmt.Sprintf(
			"%s needs an API key, so it is set up by hand (%s), in a personal project, never one tofu manages, once:", name, guided.Setup))
		for _, step := range guided.Steps {
			notes = append(notes, name+" setup: "+step)
		}
		notes = append(notes, how...)
	}
	return notes
}

func (h Held) lacks(name string) bool {
	_, found := h.Registry[name]
	return !found && h.Registry != nil
}

func (g Guided) how(place Place, name string) string {
	switch place.Kind {
	case Claude:
		home := ""
		if place.Home != "" {
			home = "CLAUDE_CONFIG_DIR=" + strings.TrimPrefix(place.Label, "claude ") + " "
		}
		return fmt.Sprintf(`%sclaude mcp add --scope user --transport http --header "%s: <key>" %s %s`, home, g.Header, name, g.URL)
	case Codex:
		return fmt.Sprintf(`codex mcp add %s --url %s, then under [mcp_servers.%s] in config.toml set env_http_headers = { "%s" = "%s" } and export %s`,
			name, g.URL, name, g.Header, g.Env, g.Env)
	case Pi:
		return fmt.Sprintf("pi mcp add %s --url %s --header %s=<key>", name, g.URL, g.Header)
	default:
		return fmt.Sprintf(`antigravity mcp add --header "%s: <key>" %s %s`, g.Header, name, g.URL)
	}
}
