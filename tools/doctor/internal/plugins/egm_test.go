package plugins_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/plugins"
)

var release = plugins.Release{Tag: "v0.2.0", Commit: "abc", From: "pinned", Relative: "git/egm"}

func TestTheReleaseComesFromTheJevBinary(t *testing.T) {
	const whole = `{"tag": "v0.2.0", "commit": "abc", "from": "pinned", "relative": "git/egm"}`
	if got, err := plugins.ReadRelease(said(whole)); err != nil || got != release {
		t.Errorf("release = %+v, %v", got, err)
	}
	for name, one := range map[string]struct {
		answer machine.Answer
		want   string
	}{
		"no build":    {machine.Answer{}, "just jev-build"},
		"a refusal":   {failed("the record is damaged"), "the record is damaged"},
		"no tag":      {said(strings.Replace(whole, "v0.2.0", "", 1)), "no whole release"},
		"no commit":   {said(strings.Replace(whole, "abc", "", 1)), "no whole release"},
		"no relative": {said(strings.Replace(whole, "git/egm", "", 1)), "no whole release"},
	} {
		if got, err := plugins.ReadRelease(one.answer); err == nil || !strings.Contains(err.Error(), one.want) {
			t.Errorf("%s: %+v, %v; want an error with %q", name, got, err, one.want)
		}
	}
}

func TestCodexIsBroughtToTheRelease(t *testing.T) {
	egm := plugins.CodexPlugin{ID: "egm@egm", Version: "0.2.0", Enabled: true}
	old, off := egm, egm
	old.Version, off.Enabled = "0.1.0", false
	const (
		marketplace = "codex plugin marketplace add google/elephant-goldfish-model --ref v0.2.0 --json"
		add         = "codex plugin add egm@egm --json"
	)
	wantSteps(t, "a Codex without EGM", release.CodexSteps("", nil), "codex has no EGM marketplace: "+marketplace+"; "+add)
	wantSteps(t, "another commit", release.CodexSteps("def", []plugins.CodexPlugin{egm}),
		"codex's EGM marketplace is not at v0.2.0: codex plugin marketplace remove egm --json; "+marketplace+"; "+add)
	for name, installed := range map[string][]plugins.CodexPlugin{"no plugin": nil, "an old one": {old}, "a disabled one": {off}} {
		wantSteps(t, name, release.CodexSteps("abc", installed), "codex has no enabled egm@egm 0.2.0: "+add)
	}
	wantSteps(t, "all right", release.CodexSteps("abc", []plugins.CodexPlugin{{ID: "x@y"}, egm}))
	wantSteps(t, "banned plugins", release.CodexSteps("abc", []plugins.CodexPlugin{egm, {ID: "warp@codex-warp"}, {ID: "antigravity@antigravity-for-claude-code"}}),
		"codex keeps warp@codex-warp, whose hooks open a window on Windows: codex plugin remove warp@codex-warp",
		"codex keeps antigravity@antigravity-for-claude-code, whose hooks open a window on Windows: codex plugin remove antigravity@antigravity-for-claude-code")
}

func TestWhatCodexListsIsReadPerMarketplace(t *testing.T) {
	var asked []string
	for _, listing := range plugins.CodexListings() {
		asked = append(asked, strings.Join(listing, " "))
	}
	wantTexts(t, "the listings", asked, "codex plugin list --json -m egm", "codex plugin list --json -m claude-code-warp",
		"codex plugin list --json -m codex-warp", "codex plugin list --json -m antigravity-for-claude-code")

	installed, err := plugins.ReadCodexPlugins(plugins.CodexListings()[0], said(`{"installed": [{"pluginId": "egm@egm", "version": "0.2.0", "enabled": true}]}`))
	if err != nil || len(installed) != 1 || installed[0] != (plugins.CodexPlugin{ID: "egm@egm", Version: "0.2.0", Enabled: true}) {
		t.Errorf("installed = %+v, %v", installed, err)
	}
	if _, err := plugins.ReadCodexPlugins(plugins.CodexListings()[1], failed("no network")); err == nil || err.Error() != "cannot read `codex plugin list --json -m claude-code-warp` (exit 1: no network)" {
		t.Errorf("error = %v", err)
	}
}

func TestTheCheckoutOfEgmsMarketplaceInCodex(t *testing.T) {
	for name, one := range map[string]struct {
		answer machine.Answer
		root   string
		fails  bool
	}{
		"there":     {said(`{"marketplaces": [{"name": "other", "root": "/o"}, {"name": "egm", "root": "/egm"}]}`), "/egm", false},
		"not there": {said(`{"marketplaces": [{"name": "other", "root": "/o"}]}`), "", false},
		"unread":    {failed("x"), "", true},
	} {
		if root, err := plugins.CodexEgmCheckout(one.answer); root != one.root || (err != nil) != one.fails {
			t.Errorf("%s: %q, %v", name, root, err)
		}
	}
}

func TestTheCommitOfACheckoutIsReadOrUnknown(t *testing.T) {
	wantTexts(t, "the question", plugins.HeadQuery("/egm"), "git", "-C", "/egm", "rev-parse", "HEAD")
	if head, err := plugins.ReadHead("/egm", said("abc\n")); head != "abc" || err != nil {
		t.Errorf("head = %q, %v", head, err)
	}
	for name, answer := range map[string]machine.Answer{"no repository": failed("fatal"), "no commit": said("")} {
		if head, err := plugins.ReadHead("/egm", answer); err == nil {
			t.Errorf("%s: head = %q", name, head)
		}
	}
}

func TestAntigravityGetsTheApprovedBundle(t *testing.T) {
	const install = ": jev pi verify-egm /pi/git/egm; agy plugin install /pi/git/egm"
	for name, one := range map[string]struct {
		answer machine.Answer
		want   []string
	}{
		"right":    {said(`[{"name": "x"}, {"name": "egm", "version": "0.2.0", "enabled": true}]`), nil},
		"no EGM":   {said(`[{"name": "x"}]`), []string{"agy has no EGM" + install}},
		"old":      {said(`[{"name": "egm", "version": "0.1.0", "enabled": true}]`), []string{"agy has EGM 0.1.0, not 0.2.0" + install}},
		"disabled": {said(`[{"name": "egm", "version": "0.2.0"}]`), []string{"agy's EGM is disabled: agy plugin enable egm"}},
		"unread":   {failed("x"), []string{"cannot read `agy plugin list --json`" + install}},
		"no JSON":  {said("no plugins"), []string{"cannot read `agy plugin list --json`" + install}},
	} {
		wantSteps(t, name, release.AntigravitySteps("agy", "/pi/git/egm", one.answer), one.want...)
	}
	wantTexts(t, "the names of its executable", plugins.AntigravityNames(), "antigravity", "agy")
}
