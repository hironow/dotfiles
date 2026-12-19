package update_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-bump/fake/machine"
	"github.com/hironow/dotfiles/tools/agent-bump/fake/registry"
	"github.com/hironow/dotfiles/tools/agent-bump/fake/releases"
	"github.com/hironow/dotfiles/tools/agent-bump/fake/repo"
	"github.com/hironow/dotfiles/tools/agent-bump/internal/bump"
	"github.com/hironow/dotfiles/tools/agent-bump/internal/update"
)

const (
	egmOld = "b3a35956759bf7f024af2ff061b2e0b44b438e4c"
	egmNew = "1111111111111111111111111111111111111111"
)

var required = []string{"LICENSE", "skills/egm_review/SKILL.md"}

func marketplaceJSON(plugin, version string) string {
	return `{"plugins": [{"name": "` + plugin + `", "source": "./plugins/` + plugin + `", "version": "` + version + `"}]}`
}

// EGM's marketplace names the plugin with a relative source and no version;
// the version lives in the plugin's own plugin.json (checked on v0.1.0/v0.1.1).
const egmMarketplace = `{"plugins": [{"name": "egm", "source": "./"}]}`

func egmPluginJSON(version string) string { return `{"name": "egm", "version": "` + version + `"}` }

type world struct {
	app      update.App
	repo     *repo.Fake
	machine  *machine.Fake
	releases *releases.Fake
}

func newWorld() world {
	r := &repo.Fake{Files: map[string]string{
		bump.ClaudePlugins: `{
  "marketplaces": {
    "openai-codex": "openai/codex-plugin-cc#v1.0.6",
    "egm": "google/elephant-goldfish-model#v0.1.0"
  },
  "plugins": ["codex@openai-codex", "egm@egm"]
}
`,
		bump.PiPackages: `["npm:pi-goal-x", "npm:@ollama/pi-web-search@0.4.0", "git:github.com/google/elephant-goldfish-model@v0.1.0"]
`,
		bump.SkillLock: `{"version": 1, "skills": [{"installed_dir": "security-audit", "source": "cloudflare/security-audit-skill", "skill_path": "skills/security-audit/SKILL.md", "skill_folder_hash": "ccbc33ed119b28c3ef7b44a7e2081ab191ad63af"}]}
`,
		bump.PiInstaller: `EGM_SOURCE = "git:github.com/google/elephant-goldfish-model@v0.1.0"
EGM_COMMIT = "` + egmOld + `"
`,
	}}
	rel := &releases.Fake{Repos: map[string]releases.Repo{
		"openai/codex-plugin-cc": {Latest: "v1.0.6", Tags: map[string]releases.Tag{
			"v1.0.5": {Commit: "c105", Files: map[string]string{".claude-plugin/marketplace.json": marketplaceJSON("codex", "1.0.5")}},
			"v1.0.6": {Commit: "c106", Files: map[string]string{".claude-plugin/marketplace.json": marketplaceJSON("codex", "1.0.6")}},
		}},
		"google/elephant-goldfish-model": {Latest: "v0.1.1", Tags: map[string]releases.Tag{
			"v0.1.1": {Commit: strings.Repeat("2", 40), Files: map[string]string{
				".claude-plugin/marketplace.json": egmMarketplace,
				".claude-plugin/plugin.json":      egmPluginJSON("0.1.1"),
				"LICENSE":                         "",
				"skills/egm-review/SKILL.md":      "",
			}},
			"v0.1.2": {Commit: egmNew, Files: map[string]string{
				".claude-plugin/marketplace.json": egmMarketplace,
				".claude-plugin/plugin.json":      egmPluginJSON("0.1.2"),
				"LICENSE":                         "",
				"skills/egm_review/SKILL.md":      "",
			}},
		}},
		"cloudflare/security-audit-skill": {Tags: map[string]releases.Tag{
			"HEAD": {Dirs: map[string]string{"skills/security-audit": "ccbc33ed119b28c3ef7b44a7e2081ab191ad63af"}},
		}},
	}}
	reg := &registry.Fake{Packages: map[string]registry.Package{
		"pi-goal-x":             {Latest: "2.0.0", Versions: []string{"1.0.0", "2.0.0"}},
		"@ollama/pi-web-search": {Latest: "0.5.0", Versions: []string{"0.4.0", "0.5.0"}},
	}}
	m := &machine.Fake{
		Installed: map[string]string{"openai-codex": "v1.0.6", "egm": "v0.1.0", "pi-goal-x": "", "@ollama/pi-web-search": "0.4.0"},
		Required:  required,
	}
	return world{
		app:      update.App{Releases: rel, Registry: reg, Repo: r, Machine: m},
		repo:     r,
		machine:  m,
		releases: rel,
	}
}

func TestPreviewNeedsOnlyDeclarations(t *testing.T) {
	w := newWorld()
	app := update.App{Repo: w.repo}
	for _, tc := range []struct{ name, version, path string }{{"egm", "v0.1.2", bump.PiInstaller}, {"security-audit", "", bump.SkillLock}, {"pi-goal-x", "2.0.0", bump.PiPackages}} {
		var out strings.Builder
		if err := app.Preview(&out, tc.name, tc.version); err != nil || !strings.Contains(out.String(), tc.path) {
			t.Fatalf("%s: %v: %s", tc.name, err, &out)
		}
	}
	if !strings.Contains(w.repo.Files[bump.PiInstaller], egmOld) {
		t.Fatal("preview rewrote EGM declaration")
	}
}

func TestBumpingAMarketplaceDownAndBackChangesTheDeclarationAndTheMachine(t *testing.T) {
	w := newWorld()
	original := w.repo.Files[bump.ClaudePlugins]
	if _, err := w.app.Bump(context.Background(), "openai-codex", "v1.0.5"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.repo.Files[bump.ClaudePlugins], `"openai/codex-plugin-cc#v1.0.5"`) {
		t.Fatalf("declaration:\n%s", w.repo.Files[bump.ClaudePlugins])
	}
	if w.machine.Installed["openai-codex"] != "v1.0.5" {
		t.Fatalf("installed %q", w.machine.Installed["openai-codex"])
	}
	if _, err := w.app.Bump(context.Background(), "openai-codex", ""); err != nil {
		t.Fatal(err)
	}
	if w.repo.Files[bump.ClaudePlugins] != original || w.machine.Installed["openai-codex"] != "v1.0.6" {
		t.Fatalf("not back at v1.0.6:\n%s", w.repo.Files[bump.ClaudePlugins])
	}
}

// An uncommitted hand edit in a declaration does not stop a bump, and a
// failed bump writes back what it read, so the edit survives (ADR 0075).
func TestAFailedBumpKeepsAnUncommittedHandEdit(t *testing.T) {
	w := newWorld()
	edited := strings.Replace(w.repo.Files[bump.ClaudePlugins], `"plugins"`, `"note": "hand edit",
  "plugins"`, 1)
	w.repo.Files[bump.ClaudePlugins] = edited
	w.machine.FailInstall = map[string]string{"openai-codex": "v1.0.5"}
	_, err := w.app.Bump(context.Background(), "openai-codex", "v1.0.5")
	if err == nil || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("got %v", err)
	}
	if w.repo.Files[bump.ClaudePlugins] != edited {
		t.Fatalf("the hand edit is gone:\n%s", w.repo.Files[bump.ClaudePlugins])
	}
}

func TestARedBaselineStopsTheBumpBeforeAnyChange(t *testing.T) {
	w := newWorld()
	w.machine.RedBaseline = map[string]bool{"openai-codex": true}
	before := w.repo.Files[bump.ClaudePlugins]
	if _, err := w.app.Bump(context.Background(), "openai-codex", "v1.0.5"); err == nil {
		t.Fatal("want a refusal")
	}
	if w.repo.Files[bump.ClaudePlugins] != before {
		t.Fatal("a refused bump wrote the declaration")
	}
}

func TestAFailedInstallRestoresTheDeclarationAndReinstallsIt(t *testing.T) {
	w := newWorld()
	w.machine.FailInstall = map[string]string{"openai-codex": "v1.0.5"}
	before := w.repo.Files[bump.ClaudePlugins]
	_, err := w.app.Bump(context.Background(), "openai-codex", "v1.0.5")
	if err == nil || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("got %v", err)
	}
	if w.repo.Files[bump.ClaudePlugins] != before || w.machine.Installed["openai-codex"] != "v1.0.6" {
		t.Fatal("not restored")
	}
}

type failingVerification struct {
	*machine.Fake
	err error
}

func (m failingVerification) Verify(context.Context, bump.Item, bump.Target) error { return m.err }

func TestFailedVerificationReportsAFailedReinstall(t *testing.T) {
	w := newWorld()
	verifyErr := errors.New("verification failed")
	w.app.Machine = failingVerification{w.machine, verifyErr}
	w.machine.FailInstall = map[string]string{"openai-codex": "v1.0.6"}
	before := w.repo.Files[bump.ClaudePlugins]
	_, err := w.app.Bump(context.Background(), "openai-codex", "v1.0.5")
	if !errors.Is(err, verifyErr) {
		t.Fatalf("want the verification failure, got %v", err)
	}
	if !strings.Contains(err.Error(), `install of "v1.0.6" failed`) {
		t.Errorf("missing failure to reinstall the restored version: %v", err)
	}
	if w.repo.Files[bump.ClaudePlugins] != before {
		t.Error("verification failed but the declaration was not restored")
	}
}

func TestDeployResolvesOneCompatibleEGMWithoutInstallingOrWriting(t *testing.T) {
	w := newWorld()
	if _, err := w.app.ResolveEGM(t.Context()); err == nil || !strings.Contains(err.Error(), "layout") {
		t.Fatalf("accepted incompatible release: %v", err)
	}
	const repo = "google/elephant-goldfish-model"
	r := w.releases.Repos[repo]
	r.Latest = "v0.1.2"
	w.releases.Repos[repo] = r
	got, err := w.app.ResolveEGM(t.Context())
	if err != nil || got.Version != r.Latest || got.Commit != r.Tags[r.Latest].Commit {
		t.Fatalf("resolved %+v: %v", got, err)
	}
	if w.machine.Installed["egm"] != "v0.1.0" || !strings.Contains(w.repo.Files[bump.PiInstaller], egmOld) {
		t.Fatal("resolution changed local state")
	}
}

func TestEGMMovesEveryPinOnlyWhenTheNewTreeHasTheRequiredFiles(t *testing.T) {
	w := newWorld()
	if _, err := w.app.Bump(context.Background(), "egm", ""); err == nil || !strings.Contains(err.Error(), "layout") {
		t.Fatalf("v0.1.1 renamed its skills; got %v", err)
	}
	if w.repo.Files[bump.PiInstaller] != `EGM_SOURCE = "git:github.com/google/elephant-goldfish-model@v0.1.0"
EGM_COMMIT = "`+egmOld+`"
` {
		t.Fatal("a refused EGM bump wrote a pin")
	}
	if _, err := w.app.Bump(context.Background(), "egm", "v0.1.2"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{bump.ClaudePlugins, bump.PiPackages, bump.PiInstaller} {
		if strings.Contains(w.repo.Files[path], "v0.1.0") {
			t.Errorf("%s still pins v0.1.0:\n%s", path, w.repo.Files[path])
		}
	}
	if !strings.Contains(w.repo.Files[bump.PiInstaller], egmNew) || w.machine.Installed["egm"] != "v0.1.2" {
		t.Fatalf("EGM commit or install not moved:\n%s", w.repo.Files[bump.PiInstaller])
	}
}

func TestBumpingAnUnpinnedPiPackageRefreshesItWithoutPinning(t *testing.T) {
	w := newWorld()
	before := w.repo.Files[bump.PiPackages]
	installed := false
	w.machine.AfterInstall = func(it bump.Item) { installed = it.Name == "pi-goal-x" }
	res, err := w.app.Bump(context.Background(), "pi-goal-x", "")
	if err != nil {
		t.Fatal(err)
	}
	if !installed || len(res.Changed) != 0 || w.repo.Files[bump.PiPackages] != before {
		t.Fatalf("want a refresh without a declaration change, got installed=%t, changed=%v", installed, res.Changed)
	}
}

func TestPiPackagesPinAndUnpin(t *testing.T) {
	w := newWorld()
	ctx := context.Background()
	if _, err := w.app.Bump(ctx, "pi-goal-x", "1.0.0"); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(w.repo.Files[bump.PiPackages], `"npm:pi-goal-x@1.0.0"`) || w.machine.Installed["pi-goal-x"] != "1.0.0" {
		t.Fatalf("pin: %s", w.repo.Files[bump.PiPackages])
	}
	res, err := w.app.Bump(ctx, "pi-goal-x", "latest")
	if err != nil {
		t.Fatal(err)
	}
	if res.From != "1.0.0" || res.To != "unpinned" {
		t.Errorf("unpin reported %q -> %q", res.From, res.To)
	}
	if !strings.Contains(w.repo.Files[bump.PiPackages], `"npm:pi-goal-x",`) || w.machine.Installed["pi-goal-x"] != "" {
		t.Fatalf("unpin: %s", w.repo.Files[bump.PiPackages])
	}
	if _, err := w.app.Bump(ctx, "pi-goal-x", "9.9.9"); err == nil {
		t.Fatal("an unpublished version must fail")
	}
}

func TestASkillMovesOnlyToItsUpstreamHead(t *testing.T) {
	w := newWorld()
	w.machine.Installed["security-audit"] = "old"
	if _, err := w.app.Bump(context.Background(), "security-audit", "v1"); !errors.Is(err, bump.ErrSkillVersion) {
		t.Fatalf("got %v", err)
	}
	if _, err := w.app.Bump(context.Background(), "security-audit", ""); err != nil {
		t.Fatal(err)
	}
	if w.machine.Installed["security-audit"] != "" {
		t.Fatalf("installed %q, want upstream HEAD", w.machine.Installed["security-audit"])
	}
}

func TestASkillAlreadyAtHeadReportsNoChange(t *testing.T) {
	w := newWorld()
	res, err := w.app.Bump(context.Background(), "security-audit", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Changed) != 0 || res.From != res.To {
		t.Fatalf("nothing moved, but the result says %+v", res)
	}
}

func TestAMovedSkillReportsItsNewHash(t *testing.T) {
	w := newWorld()
	const next = "dddddddddddddddddddddddddddddddddddddddd"
	// skills_lock.py writes the new hash into the declaration.
	w.machine.AfterInstall = func(bump.Item) {
		w.repo.Files[bump.SkillLock] = strings.Replace(
			w.repo.Files[bump.SkillLock], "ccbc33ed119b28c3ef7b44a7e2081ab191ad63af", next, 1)
	}
	res, err := w.app.Bump(context.Background(), "security-audit", "")
	if err != nil {
		t.Fatal(err)
	}
	if res.From != "ccbc33ed119b" || res.To != "dddddddddddd" || len(res.Changed) != 1 || res.Changed[0] != bump.SkillLock {
		t.Fatalf("got %+v", res)
	}
}

func TestAnUndeclaredNameIsRefused(t *testing.T) {
	w := newWorld()
	if _, err := w.app.Bump(context.Background(), "brand-new", ""); !errors.Is(err, bump.ErrUndeclared) {
		t.Fatalf("got %v", err)
	}
}

func tableByName(t *testing.T, w world) map[string]bump.Row {
	t.Helper()
	rows, err := w.app.Table(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bump.Row{}
	for _, r := range rows {
		got[r.Name] = r
	}
	return got
}

func TestTableShowsCurrentAndNewestForEveryItem(t *testing.T) {
	got := tableByName(t, newWorld())
	for name, want := range map[string][2]string{
		"openai-codex":          {"v1.0.6", "v1.0.6"},
		"egm":                   {"v0.1.0", "v0.1.1"},
		"pi-goal-x":             {"unpinned", "2.0.0"},
		"@ollama/pi-web-search": {"0.4.0", "0.5.0"},
		"security-audit":        {"ccbc33ed119b", "ccbc33ed119b"},
	} {
		if r := got[name]; r.Current != want[0] || r.Latest != want[1] {
			t.Errorf("%s: got %+v, want current %q latest %q", name, r, want[0], want[1])
		}
	}
	if !got["egm"].Newer || !got["@ollama/pi-web-search"].Newer || got["openai-codex"].Newer || got["security-audit"].Newer {
		t.Errorf("newer flags: %+v", got)
	}
	if note := got["security-audit"].Note; note != "" {
		t.Errorf("matching skill tree SHAs reported a problem: %s", note)
	}
}

func TestTableReportsLookupErrorsInsteadOfUpdates(t *testing.T) {
	w := newWorld()
	w.app.Registry = &registry.Fake{}
	delete(w.releases.Repos, "cloudflare/security-audit-skill")
	w.repo.Files[bump.SkillLock] = `{"version": 1, "skills": [
		{"installed_dir":"first","source":"cloudflare/security-audit-skill","skill_path":"first/SKILL.md"},
		{"installed_dir":"second","source":"cloudflare/security-audit-skill","skill_path":"second/SKILL.md"}
	]}`
	got := tableByName(t, w)
	for name, cause := range map[string]string{
		"@ollama/pi-web-search": "no package",
		"first":                 "no such repository",
		"second":                "no such repository",
	} {
		if r := got[name]; r.Newer || !strings.Contains(r.Note, cause) {
			t.Errorf("%s: want lookup error %q and no update, got %+v", name, cause, r)
		}
	}
}

// A hand edit saved while the installers run must survive a failed bump:
// restore puts back only a file that still holds exactly what the bump wrote,
// and then does not reinstall from a declaration it did not restore.
func TestAFailedBumpKeepsAnEditSavedWhileItRan(t *testing.T) {
	w := newWorld()
	var saved string
	w.machine.AfterInstall = func(bump.Item) {
		if saved == "" {
			saved = w.repo.Files[bump.ClaudePlugins] + "\n"
			w.repo.Files[bump.ClaudePlugins] = saved
		}
	}
	w.machine.FailInstall = map[string]string{"openai-codex": "v1.0.5"}
	_, err := w.app.Bump(context.Background(), "openai-codex", "v1.0.5")
	if err == nil || !strings.Contains(err.Error(), "changed while the bump ran") || !strings.Contains(err.Error(), "restored nothing else") {
		t.Fatalf("got %v", err)
	}
	if w.repo.Files[bump.ClaudePlugins] != saved {
		t.Fatal("restore overwrote an edit saved during the bump")
	}
	if w.machine.Installed["openai-codex"] != "v1.0.6" {
		t.Fatalf("reinstalled from a declaration it did not restore: %q", w.machine.Installed["openai-codex"])
	}
}

// A write that fails part way restores only the files already written.
func TestAFailedWriteRestoresOnlyWhatWasWritten(t *testing.T) {
	w := newWorld()
	w.repo.FailWrite = map[string]bool{bump.PiInstaller: true}
	before := map[string]string{}
	for k, v := range w.repo.Files {
		before[k] = v
	}
	_, err := w.app.Bump(context.Background(), "egm", "v0.1.2")
	if err == nil || strings.Contains(err.Error(), "changed while the bump ran") {
		t.Fatalf("got %v", err)
	}
	for path, content := range before {
		if w.repo.Files[path] != content {
			t.Errorf("%s was not restored", path)
		}
	}
}
