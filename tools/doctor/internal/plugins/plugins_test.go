package plugins_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/plugins"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
)

const declaration = `{
	"marketplaces": {
		"pinned": "owner/pinned#v1.0.6",
		"moving": "owner/moving",
		"egm": "google/elephant-goldfish-model#v0.2.0",
		"ours": "./.claude-plugin/marketplace.json"
	},
	"plugins": ["one@pinned", "two@moving", "three@ours", "egm@egm"],
	"disabled": ["loud@moving"],
	"retired": {"2026-10-gcp": ["sql@moving", "store@moving"], "2026-11-hookify": ["hookify@moving"]}
}`

func parse(t *testing.T, text, root string) plugins.Declared {
	t.Helper()
	declared, err := plugins.Parse([]byte(text), root)
	if err != nil {
		t.Fatal(err)
	}
	return declared
}

// wantSteps compares steps written as `why: command; command`.
func wantSteps(t *testing.T, what string, steps []reconcile.Step, want ...string) {
	t.Helper()
	var got []string
	for _, step := range steps {
		var commands []string
		for _, command := range step.Commands {
			commands = append(commands, strings.Join(command, " "))
		}
		got = append(got, step.Why+": "+strings.Join(commands, "; "))
	}
	wantTexts(t, what, got, want...)
}

func wantTexts(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s =\n  %s\nwant\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

func said(text string) machine.Answer { return machine.Answer{Found: true, Stdout: text} }

func failed(why string) machine.Answer {
	return machine.Answer{Found: true, ExitCode: 1, Stderr: why}
}

func TestADeclarationWithNothingToShareIsRefused(t *testing.T) {
	for name, text := range map[string]string{
		"no file":             ``,
		"no marketplaces":     `{"plugins": ["a@b"]}`,
		"no plugins":          `{"marketplaces": {"b": "o/b"}}`,
		"shared and disabled": `{"marketplaces": {"b": "o/b"}, "plugins": ["a@b"], "disabled": ["a@b"]}`,
		"shared and retired":  `{"marketplaces": {"b": "o/b"}, "plugins": ["a@b"], "retired": {"m": ["a@b"]}}`,
	} {
		if declared, err := plugins.Parse([]byte(text), "/x"); err == nil {
			t.Errorf("%s was read as %+v", name, declared)
		}
	}
}

func TestAnEmptyHomeGetsEveryMarketplaceAndThenEveryPlugin(t *testing.T) {
	declared := parse(t, declaration, "/home/me/dotfiles")
	wantSteps(t, "the marketplaces", declared.MarketplaceSteps(nil),
		"marketplace egm is missing: claude plugin marketplace add google/elephant-goldfish-model#v0.2.0 --scope user",
		"marketplace moving is missing: claude plugin marketplace add owner/moving --scope user",
		"marketplace ours is missing: claude plugin marketplace add /home/me/dotfiles/.claude-plugin/marketplace.json --scope user",
		"marketplace pinned is missing: claude plugin marketplace add owner/pinned#v1.0.6 --scope user")
	wantSteps(t, "the plugins", declared.PluginSteps(nil, plugins.Record{}),
		"one@pinned is not installed for the user: claude plugin install one@pinned --scope user",
		"two@moving is not installed for the user: claude plugin install two@moving --scope user",
		"three@ours is not installed for the user: claude plugin install three@ours --scope user",
		"egm@egm is not installed for the user: claude plugin install egm@egm --scope user")
}

func TestAMarketplaceFromElsewhereIsReplaced(t *testing.T) {
	const listed = `[
		{"name": "pinned", "repo": "owner/pinned", "ref": "v1.0.5"},
		{"name": "moving", "repo": "someone/moving"},
		{"name": "egm", "repo": "google/elephant-goldfish-model", "ref": "v0.2.0"},
		{"name": "ours", "path": "/elsewhere/.claude-plugin/marketplace.json"},
		{"name": "theirs", "repo": "x/y"}]`
	marketplaces, err := plugins.ReadMarketplaces(said(listed))
	if err != nil {
		t.Fatal(err)
	}
	wantSteps(t, "the marketplaces", parse(t, declaration, "/home/me").MarketplaceSteps(marketplaces),
		"marketplace moving is not owner/moving: claude plugin marketplace remove moving --scope user; claude plugin marketplace add owner/moving --scope user",
		"marketplace ours is not /home/me/.claude-plugin/marketplace.json: claude plugin marketplace remove ours --scope user; claude plugin marketplace add /home/me/.claude-plugin/marketplace.json --scope user",
		"marketplace pinned is not owner/pinned#v1.0.6: claude plugin marketplace remove pinned --scope user; claude plugin marketplace add owner/pinned#v1.0.6 --scope user")
}

func TestALocalMarketplaceIsKnownByItsPath(t *testing.T) {
	for _, one := range []struct {
		root, listed string
		steps        int
	}{
		{"/home/me", "/home/me/.claude-plugin/marketplace.json", 0},
		{"/home/me", "/home/Me/.claude-plugin/marketplace.json", 1},
		{"/home/me", "/home/me/./.claude-plugin/marketplace.json", 0},
		{"/home/me", "", 1},
		{`C:\Users\me`, `C:\Users\me\.claude-plugin\marketplace.json`, 0},
		{`C:\Users\me`, `c:/users/Me/.claude-plugin/marketplace.json`, 0},
		{`C:\Users\me`, `C:\Users\you\.claude-plugin\marketplace.json`, 1},
	} {
		declared := parse(t, `{"marketplaces": {"ours": "./.claude-plugin/marketplace.json"}, "plugins": ["a@ours"]}`, one.root)
		steps := declared.MarketplaceSteps([]plugins.ListedMarketplace{{Name: "ours", Path: one.listed}})
		if len(steps) != one.steps {
			t.Errorf("a checkout at %s and a marketplace at %q give %+v", one.root, one.listed, steps)
		}
	}
	windows := parse(t, `{"marketplaces": {"ours": "./.claude-plugin/marketplace.json"}, "plugins": ["a@ours"]}`, `C:\Users\me`)
	if got := windows.Marketplaces[0].Source; got != `C:\Users\me\.claude-plugin\marketplace.json` {
		t.Errorf("Claude Code is given the path %s", got)
	}
}

func TestThePluginsOfAHomeConverge(t *testing.T) {
	const right = `{"id": "one@pinned", "scope": "user", "version": "1.0.6", "enabled": true},
		{"id": "two@moving", "scope": "user", "version": "9", "enabled": true},
		{"id": "three@ours", "scope": "user", "version": "0.1", "enabled": true},
		{"id": "egm@egm", "scope": "user", "version": "0.2.0", "enabled": true}`
	declared := parse(t, declaration, "/x")
	steps := func(items string) []reconcile.Step {
		t.Helper()
		listed, err := plugins.ReadPlugins(said("[" + items + "]"))
		if err != nil {
			t.Fatal(err)
		}
		return declared.PluginSteps(listed, plugins.ParseRecord([]byte(`{"retired": ["2026-11-hookify"]}`)))
	}
	wantSteps(t, "a home that is right", steps(right))
	wantSteps(t, "an old version", steps(strings.Replace(right, `"1.0.6"`, `"1.0.5"`, 1)),
		"one@pinned is 1.0.5, not 1.0.6: claude plugin uninstall one@pinned --scope user; claude plugin install one@pinned --scope user")
	wantSteps(t, "a disabled plugin", steps(strings.Replace(right, `"9", "enabled": true`, `"9", "enabled": false`, 1)),
		"two@moving is disabled: claude plugin enable two@moving --scope user")
	wantSteps(t, "a plugin of one project only", steps(strings.Replace(right, `"three@ours", "scope": "user"`, `"three@ours", "scope": "project"`, 1)),
		"three@ours is not installed for the user: claude plugin install three@ours --scope user")
	wantSteps(t, "plugins to switch off", steps(right+`,
		{"id": "loud@moving", "scope": "user", "enabled": true},
		{"id": "sql@moving", "scope": "user", "enabled": true},
		{"id": "store@moving", "scope": "user", "enabled": false},
		{"id": "hookify@moving", "scope": "user", "enabled": true}`),
		"loud@moving is declared disabled: claude plugin disable loud@moving --scope user",
		"sql@moving is retired by 2026-10-gcp: claude plugin disable sql@moving --scope user")
}

func TestATagThatIsNoVersionSaysNothingAboutThePlugin(t *testing.T) {
	for tag, want := range map[string]int{"v1.2.3": 1, "1.2.3": 1, "main": 0, "v1.2": 0, "v1.2.3.4": 0, "v1..3": 0, "v1.2.3-rc1": 0} {
		declared := parse(t, `{"marketplaces": {"b": "o/b#`+tag+`"}, "plugins": ["a@b"]}`, "/x")
		steps := declared.PluginSteps([]plugins.Installed{{ID: "a@b", Scope: "user", Version: "0", Enabled: true}}, plugins.Record{})
		if len(steps) != want {
			t.Errorf("the tag %s gives %+v", tag, steps)
		}
	}
	declared := parse(t, `{"marketplaces": {"b": "o/b"}, "plugins": ["a@other"]}`, "/x")
	if steps := declared.PluginSteps([]plugins.Installed{{ID: "a@other", Scope: "user", Enabled: true}}, plugins.Record{}); steps != nil {
		t.Errorf("a plugin of a marketplace nobody declared gives %+v", steps)
	}
}

func TestADeployedEgmReleaseMovesOnlyEgm(t *testing.T) {
	declared := parse(t, declaration, "/x")
	release := plugins.Release{Tag: "v0.3.0", Commit: "c", From: "deploy"}
	var sources []string
	for _, marketplace := range declared.Following(release).Marketplaces {
		sources = append(sources, marketplace.Source)
	}
	wantTexts(t, "the sources", sources, "google/elephant-goldfish-model#v0.3.0", "owner/moving", "/x/.claude-plugin/marketplace.json", "owner/pinned#v1.0.6")
	if got := declared.Marketplaces[0].Source; got != "google/elephant-goldfish-model#v0.2.0" {
		t.Errorf("the declaration itself changed: %s", got)
	}
	release.From = "pinned"
	if got := declared.Following(release).Marketplaces[0].Source; got != "google/elephant-goldfish-model#v0.2.0" {
		t.Errorf("the pin of Jev moved the declaration to %s", got)
	}
}

func TestOnlyEgmLeavesEverythingElseOut(t *testing.T) {
	whole := parse(t, declaration, "/x")
	if got := whole.For(plugins.Command{}); len(got.Plugins) != len(whole.Plugins) || got.Retired == nil {
		t.Errorf("a plain run is about %+v", got)
	}
	only := whole.For(plugins.Command{EgmOnly: true})
	if len(only.Marketplaces) != 1 || only.Marketplaces[0].Name != "egm" || !slices.Equal(only.Plugins, []string{"egm@egm"}) || only.Disabled != nil || only.Retired != nil {
		t.Errorf("only EGM = %+v", only)
	}
}
