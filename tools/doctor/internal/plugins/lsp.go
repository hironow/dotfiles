package plugins

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/goccy/go-json"
)

func command(words []string) string { return strings.Join(words, " ") }

func list(names []string) string { return strings.Join(names, ", ") }

// Servers are the language servers that the shared plugins start. A plugin
// only names the command; the command itself has to be on this machine.
type Servers struct {
	problems []string
	plugins  map[string][]string
}

// Manifest is the file in which a marketplace says what its plugins hold.
type Manifest struct {
	Marketplace string
	Path        string
}

// Manifests are the files to read for the shared plugins, as a home lists its
// marketplaces.
func (d Declared) Manifests(listed []ListedMarketplace) []Manifest {
	var manifests []Manifest
	for _, marketplace := range listed {
		used := slices.ContainsFunc(d.Plugins, func(plugin string) bool {
			return strings.HasSuffix(plugin, "@"+marketplace.Name)
		})
		if !used {
			continue
		}
		place := marketplace.Path
		if place == "" {
			place = marketplace.InstallLocation + "/.claude-plugin/marketplace.json"
		}
		manifests = append(manifests, Manifest{Marketplace: marketplace.Name, Path: place})
	}
	return manifests
}

// Add takes one manifest. Homes keep copies of their own, so every home's
// count. A path to a file with the servers is not followed.
func (s *Servers) Add(d Declared, manifest Manifest, text []byte) {
	var file struct {
		Plugins []struct {
			Name    string          `json:"name"`
			Servers json.RawMessage `json:"lspServers"`
		} `json:"plugins"`
	}
	if json.Unmarshal(text, &file) != nil {
		problem := "cannot read the manifest of the marketplace " + manifest.Marketplace
		if !slices.Contains(s.problems, problem) {
			s.problems = append(s.problems, problem)
		}
		return
	}
	if s.plugins == nil {
		s.plugins = map[string][]string{}
	}
	for _, entry := range file.Plugins {
		plugin := entry.Name + "@" + manifest.Marketplace
		var servers map[string]struct {
			Command string `json:"command"`
		}
		if !slices.Contains(d.Plugins, plugin) || json.Unmarshal(entry.Servers, &servers) != nil {
			continue
		}
		for _, server := range servers {
			if server.Command != "" && !slices.Contains(s.plugins[server.Command], plugin) {
				s.plugins[server.Command] = append(s.plugins[server.Command], plugin)
			}
		}
	}
}

// Commands are the servers to start once on this machine.
func (s *Servers) Commands() []string { return slices.Sorted(maps.Keys(s.plugins)) }

// VersionQuery makes a server answer and end. gopls knows no `--version`.
func VersionQuery(server string) []string {
	if server == "gopls" {
		return []string{server, "version"}
	}
	return []string{server, "--version"}
}

// Problems say which servers do not start here. One on PATH may still do
// nothing: rustup's proxy waits for a component that nobody added.
func (s *Servers) Problems(answers Answers) []string {
	problems := slices.Clone(s.problems)
	for _, server := range s.Commands() {
		answer := answers[server]
		if answer.Worked() {
			continue
		}
		why := "is not on PATH"
		if answer.Found {
			why = fmt.Sprintf("does not answer `%s` (%s)", command(VersionQuery(server)), answer.Failure())
		}
		users := slices.Sorted(slices.Values(s.plugins[server]))
		problems = append(problems, fmt.Sprintf(
			"%s needs `%s` for its LSP server, but it %s; provide it with mise (config/mise/config.toml)", list(users), server, why))
	}
	return problems
}
