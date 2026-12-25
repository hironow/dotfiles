package plugins

import (
	"fmt"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
)

// ListedMarketplace is a marketplace as a Claude home lists it.
type ListedMarketplace struct {
	Name string `json:"name"`
	Repo string `json:"repo"`
	Ref  string `json:"ref"`
	// Path is the file of a local marketplace.
	Path string `json:"path"`
	// InstallLocation is the home's own copy of any other.
	InstallLocation string `json:"installLocation"`
}

// Installed is a plugin as a Claude home lists it.
type Installed struct {
	ID          string `json:"id"`
	Scope       string `json:"scope"`
	Version     string `json:"version"`
	Enabled     bool   `json:"enabled"`
	LastUpdated string `json:"lastUpdated"`
	// ReadFromFolder is the folder of a plugin that Claude Code reads where
	// it stands. It can change under the same version.
	ReadFromFolder string `json:"readFromFolder"`
}

// MarketplaceList asks a home for its marketplaces.
func MarketplaceList() []string { return []string{"claude", "plugin", "marketplace", "list", "--json"} }

// PluginList asks a home for its plugins.
func PluginList() []string { return []string{"claude", "plugin", "list", "--json"} }

// ReadMarketplaces reads the answer to MarketplaceList.
func ReadMarketplaces(answer machine.Answer) ([]ListedMarketplace, error) {
	return reconcile.List[ListedMarketplace](MarketplaceList(), answer)
}

// ReadPlugins reads the answer to PluginList.
func ReadPlugins(answer machine.Answer) ([]Installed, error) {
	return reconcile.List[Installed](PluginList(), answer)
}

func forUser(command ...string) []string {
	return slices.Concat([]string{"claude", "plugin"}, command, []string{"--scope", "user"})
}

// MarketplaceSteps bring a home's marketplaces to the declaration. Replacing
// one uninstalls its plugins, so these steps come before PluginSteps.
func (d Declared) MarketplaceSteps(listed []ListedMarketplace) []reconcile.Step {
	var steps []reconcile.Step
	for _, marketplace := range d.Marketplaces {
		thing, add := "marketplace "+marketplace.Name, forUser("marketplace", "add", marketplace.Source)
		i := slices.IndexFunc(listed, func(l ListedMarketplace) bool { return l.Name == marketplace.Name })
		switch {
		case i < 0:
			steps = append(steps, reconcile.Step{
				Thing:    thing,
				Why:      thing + " is missing",
				Commands: [][]string{add},
			})
		case !marketplace.is(listed[i]):
			steps = append(steps, reconcile.Step{
				Thing:    thing,
				Why:      thing + " is not " + marketplace.Source,
				Replaces: true,
				Commands: [][]string{forUser("marketplace", "remove", marketplace.Name), add},
			})
		}
	}
	return steps
}

func (m Marketplace) is(listed ListedMarketplace) bool {
	if m.Local {
		return samePath(listed.Path, m.Source)
	}
	repo, ref, _ := strings.Cut(m.Source, "#")
	return listed.Repo == repo && listed.Ref == ref
}

// release is the plugin version a tag stands for: v1.0.6 is 1.0.6. A tag that
// is no version says nothing about the plugin.
func (m Marketplace) release() string {
	_, ref, _ := strings.Cut(m.Source, "#")
	version := strings.TrimPrefix(ref, "v")
	parts := strings.Split(version, ".")
	if len(parts) != 3 {
		return ""
	}
	for _, part := range parts {
		if part == "" || strings.Trim(part, "0123456789") != "" {
			return ""
		}
	}
	return version
}

func (d Declared) marketplaceOf(plugin string) Marketplace {
	_, name, _ := strings.Cut(plugin, "@")
	for _, marketplace := range d.Marketplaces {
		if marketplace.Name == name {
			return marketplace
		}
	}
	return Marketplace{}
}

// userInstall finds a plugin's install in the user scope; no other counts.
func userInstall(listed []Installed, plugin string) (Installed, bool) {
	for _, installed := range listed {
		if installed.ID == plugin && installed.Scope == "user" {
			return installed, true
		}
	}
	return Installed{}, false
}

func on(listed []Installed, plugin string) bool {
	installed, found := userInstall(listed, plugin)
	return found && installed.Enabled
}

// PluginSteps bring a home's plugins to the declaration: the shared ones
// installed and enabled, the others switched off.
func (d Declared) PluginSteps(listed []Installed, record Record) []reconcile.Step {
	var steps []reconcile.Step
	say := func(plugin, why string, commands ...[]string) {
		steps = append(steps, reconcile.Step{Thing: plugin, Why: plugin + why, Commands: commands})
	}
	for _, plugin := range d.Plugins {
		install := forUser("install", plugin)
		installed, found := userInstall(listed, plugin)
		want := d.marketplaceOf(plugin).release()
		switch {
		case !found:
			say(plugin, " is not installed for the user", install)
		case want != "" && installed.Version != want:
			steps = append(steps, reconcile.Step{
				Thing:    plugin,
				Why:      fmt.Sprintf("%s is %s, not %s", plugin, installed.Version, want),
				Replaces: true,
				Commands: [][]string{forUser("uninstall", plugin), install},
			})
		case !installed.Enabled:
			say(plugin, " is disabled", forUser("enable", plugin))
		}
	}
	for _, plugin := range d.Disabled {
		if on(listed, plugin) {
			say(plugin, " is declared disabled", forUser("disable", plugin))
		}
	}
	for _, migration := range d.Retired {
		if !record.pending(migration) {
			continue
		}
		for _, plugin := range migration.Plugins {
			if on(listed, plugin) {
				say(plugin, " is retired by "+migration.ID, forUser("disable", plugin))
			}
		}
	}
	return steps
}
