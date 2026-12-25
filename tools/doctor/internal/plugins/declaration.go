// Package plugins holds what the agents' plugins should be: the set every
// Claude home shares (ADR-0056), and what Codex and Antigravity need. It
// compares that with what each agent lists and says what puts it right.
//
// Every change goes through the agent's own command line. The package is
// pure: values in, values out.
package plugins

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/goccy/go-json"
)

const (
	// Declaration is what every Claude home shares, below the checkout.
	Declaration = "dump/harness/claude-plugins.json"

	egmName        = "egm"
	egmPlugin      = "egm@egm"
	egmMarketplace = "google/elephant-goldfish-model"
)

// Declared is what every Claude home shares.
type Declared struct {
	Marketplaces []Marketplace
	// Plugins are written `plugin@marketplace`.
	Plugins []string
	// Disabled plugins are switched off on every run.
	Disabled []string
	// Retired migrations switch their plugins off once per home.
	Retired []Migration
}

// Marketplace is where plugins come from.
type Marketplace struct {
	Name string
	// Source is `owner/repo`, `owner/repo#ref`, or the full path of a file
	// of this checkout.
	Source string
	Local  bool
}

// Migration switches plugins off once. A person who enables one of them later
// keeps it.
type Migration struct {
	ID      string
	Plugins []string
}

// Parse reads the declaration. root is the full path of the checkout: Claude
// Code wants a marketplace in a file by its full path.
func Parse(raw []byte, root string) (Declared, error) {
	var file struct {
		Marketplaces map[string]string   `json:"marketplaces"`
		Plugins      []string            `json:"plugins"`
		Disabled     []string            `json:"disabled"`
		Retired      map[string][]string `json:"retired"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		return Declared{}, err
	}
	if len(file.Marketplaces) == 0 || len(file.Plugins) == 0 {
		return Declared{}, errors.New("it needs marketplaces and plugins")
	}
	declared := Declared{Plugins: file.Plugins, Disabled: file.Disabled}
	for _, name := range slices.Sorted(maps.Keys(file.Marketplaces)) {
		source, local := strings.CutPrefix(file.Marketplaces[name], "./")
		if local {
			source = below(root, source)
		}
		declared.Marketplaces = append(declared.Marketplaces, Marketplace{Name: name, Source: source, Local: local})
	}
	off := slices.Clone(file.Disabled)
	for _, id := range slices.Sorted(maps.Keys(file.Retired)) {
		declared.Retired = append(declared.Retired, Migration{ID: id, Plugins: file.Retired[id]})
		off = append(off, file.Retired[id]...)
	}
	for _, plugin := range file.Plugins {
		if slices.Contains(off, plugin) {
			return Declared{}, fmt.Errorf("%s is both shared and switched off", plugin)
		}
	}
	return declared, nil
}

// below joins a path with the separator its folder uses.
func below(root, name string) string {
	if strings.Contains(root, `\`) {
		return root + `\` + strings.ReplaceAll(name, "/", `\`)
	}
	return root + "/" + name
}

// samePath compares two full paths. Windows takes both slashes and either
// case.
func samePath(a, b string) bool {
	a, b = path.Clean(strings.ReplaceAll(a, `\`, "/")), path.Clean(strings.ReplaceAll(b, `\`, "/"))
	if strings.HasPrefix(a, "/") {
		return a == b
	}
	return strings.EqualFold(a, b)
}

// Following moves EGM to the release that a deploy resolved.
func (d Declared) Following(release Release) Declared {
	if release.From != fromDeploy {
		return d
	}
	d.Marketplaces = slices.Clone(d.Marketplaces)
	for i, marketplace := range d.Marketplaces {
		if marketplace.Name == egmName {
			repo, _, _ := strings.Cut(marketplace.Source, "#")
			d.Marketplaces[i].Source = repo + "#" + release.Tag
		}
	}
	return d
}

// For is the part of the declaration that a command is about: all of it, or
// EGM alone.
func (d Declared) For(command Command) Declared {
	if !command.EgmOnly {
		return d
	}
	return Declared{
		Marketplaces: slices.DeleteFunc(slices.Clone(d.Marketplaces), func(m Marketplace) bool { return m.Name != egmName }),
		Plugins:      slices.DeleteFunc(slices.Clone(d.Plugins), func(plugin string) bool { return plugin != egmPlugin }),
	}
}
