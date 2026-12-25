package plugins

import (
	"errors"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
)

// fromDeploy is the origin of a release that `just deploy` resolved. Any
// other is the pin in the Jev binary.
const fromDeploy = "deploy"

// Release is the EGM release in force. The pin lives in the Jev binary and
// nowhere else.
type Release struct {
	Tag    string `json:"tag"`
	Commit string `json:"commit"`
	From   string `json:"from"`
	// Relative is where the bundle stands inside a Pi home.
	Relative string `json:"relative"`
}

// ReleaseQuery asks the Jev binary for the release.
func ReleaseQuery() []string { return []string{"jev", "pi", "egm-release", "--json"} }

// ReadRelease reads the answer to ReleaseQuery.
func ReadRelease(answer machine.Answer) (Release, error) {
	if !answer.Found {
		return Release{}, errors.New("the EGM release is unknown: this machine has no Jev build; run: just jev-build")
	}
	var release Release
	if err := reconcile.Read(ReleaseQuery(), answer, &release); err != nil {
		return Release{}, err
	}
	if release.Tag == "" || release.Commit == "" || release.Relative == "" {
		return Release{}, errors.New("cannot read `" + command(ReleaseQuery()) + "` (it names no whole release)")
	}
	return release, nil
}

func (r Release) version() string { return strings.TrimPrefix(r.Tag, "v") }

// codexBanned are the plugins Codex must not keep. Codex runs a plugin's hook
// without a `commandWindows` through `pwsh -Command`; pwsh opens the `.sh`
// with whatever Windows opens it with, and that window takes the focus on
// every tool call. The two warp plugins serve only the Warp terminal. Claude
// Code runs hooks through Git Bash and keeps antigravity's.
func codexBanned() []string {
	return []string{"warp@claude-code-warp", "warp@codex-warp", "antigravity@antigravity-for-claude-code"}
}

// AntigravityNames are the names of its executable, best first: mise calls it
// `antigravity`, and `agy` is older.
func AntigravityNames() []string { return []string{"antigravity", "agy"} }

// CodexMarketplaces asks Codex for its marketplaces.
func CodexMarketplaces() []string {
	return []string{"codex", "plugin", "marketplace", "list", "--json"}
}

// CodexEgmCheckout is the folder in which Codex keeps EGM's marketplace; none
// when it has no such marketplace.
func CodexEgmCheckout(answer machine.Answer) (string, error) {
	var listed struct {
		Marketplaces []struct {
			Name string `json:"name"`
			Root string `json:"root"`
		} `json:"marketplaces"`
	}
	if err := reconcile.Read(CodexMarketplaces(), answer, &listed); err != nil {
		return "", err
	}
	for _, marketplace := range listed.Marketplaces {
		if marketplace.Name == egmName {
			return marketplace.Root, nil
		}
	}
	return "", nil
}

// HeadQuery asks for the commit of a checkout.
func HeadQuery(checkout string) []string { return []string{"git", "-C", checkout, "rev-parse", "HEAD"} }

// ReadHead reads the answer to HeadQuery.
func ReadHead(checkout string, answer machine.Answer) (string, error) {
	head := answer.Said()
	if head == "" {
		return "", errors.New("cannot read `" + command(HeadQuery(checkout)) + "`")
	}
	return head, nil
}

// CodexListings ask for the plugins of each marketplace that matters. Asking
// for all of them would wait for every remote marketplace.
func CodexListings() [][]string {
	markets := []string{egmName}
	for _, plugin := range codexBanned() {
		_, market, _ := strings.Cut(plugin, "@")
		markets = append(markets, market)
	}
	var listings [][]string
	for _, market := range markets {
		listings = append(listings, []string{"codex", "plugin", "list", "--json", "-m", market})
	}
	return listings
}

// CodexPlugin is a plugin as Codex lists it.
type CodexPlugin struct {
	ID      string `json:"pluginId"`
	Version string `json:"version"`
	Enabled bool   `json:"enabled"`
}

// ReadCodexPlugins reads the answer to one of CodexListings.
func ReadCodexPlugins(listing []string, answer machine.Answer) ([]CodexPlugin, error) {
	var listed struct {
		Installed []CodexPlugin `json:"installed"`
	}
	err := reconcile.Read(listing, answer, &listed)
	return listed.Installed, err
}

// CodexSteps give Codex EGM at the release and take the banned plugins away.
// head is the commit of its EGM marketplace, or none. Codex keeps a
// marketplace at the ref it was added with, so a new tag needs a new add.
func (r Release) CodexSteps(head string, installed []CodexPlugin) []reconcile.Step {
	codex := func(words ...string) []string { return append([]string{"codex", "plugin"}, words...) }
	var steps []reconcile.Step
	say := func(thing, why string, commands ...[]string) {
		steps = append(steps, reconcile.Step{Thing: thing, Why: why, Commands: commands})
	}
	addMarketplace := codex("marketplace", "add", egmMarketplace, "--ref", r.Tag, "--json")
	add := codex("add", egmPlugin, "--json")
	current := slices.Contains(installed, CodexPlugin{ID: egmPlugin, Version: r.version(), Enabled: true})
	switch {
	case head == "":
		say(egmPlugin, "codex has no EGM marketplace", addMarketplace, add)
	case head != r.Commit:
		steps = append(steps, reconcile.Step{
			Thing:    egmPlugin,
			Why:      "codex's EGM marketplace is not at " + r.Tag,
			Replaces: true,
			Commands: [][]string{codex("marketplace", "remove", egmName, "--json"), addMarketplace, add},
		})
	case !current:
		say(egmPlugin, "codex has no enabled "+egmPlugin+" "+r.version(), add)
	}
	for _, plugin := range codexBanned() {
		if slices.ContainsFunc(installed, func(p CodexPlugin) bool { return p.ID == plugin }) {
			say(plugin, "codex keeps "+plugin+", whose hooks open a window on Windows", codex("remove", plugin))
		}
	}
	return steps
}

// AntigravityListing asks Antigravity, by the name it was found with, for its
// plugins.
func AntigravityListing(name string) []string { return []string{name, "plugin", "list", "--json"} }

// AntigravitySteps give Antigravity EGM at the release, from the bundle that
// Pi holds: Jev approves the bundle first. A list that cannot be read means
// an install again; it replaces what is there.
func (r Release) AntigravitySteps(name, bundle string, answer machine.Answer) []reconcile.Step {
	type plugin struct {
		Name    string `json:"name"`
		Version string `json:"version"`
		Enabled bool   `json:"enabled"`
	}
	one := func(why string, commands ...[]string) []reconcile.Step {
		return []reconcile.Step{{Thing: egmName, Why: why, Commands: commands}}
	}
	install := [][]string{{"jev", "pi", "verify-egm", bundle}, {name, "plugin", "install", bundle}}
	listed, err := reconcile.List[plugin](AntigravityListing(name), answer)
	if err != nil {
		// Without the reason: it may differ when the list is read again.
		return one("cannot read `"+command(AntigravityListing(name))+"`", install...)
	}
	i := slices.IndexFunc(listed, func(p plugin) bool { return p.Name == egmName })
	switch {
	case i < 0:
		return one(name+" has no EGM", install...)
	case listed[i].Version != r.version():
		return one(name+" has EGM "+listed[i].Version+", not "+r.version(), install...)
	case !listed[i].Enabled:
		return one(name+"'s EGM is disabled", []string{name, "plugin", "enable", egmName})
	}
	return nil
}
