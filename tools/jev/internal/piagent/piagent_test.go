package piagent_test

import (
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
)

func TestNpmName(t *testing.T) {
	for source, want := range map[string]string{
		"npm:pi-web-access":         "pi-web-access",
		"npm:pi-web-access@0.37.0":  "pi-web-access",
		"npm:@scope/name":           "@scope/name",
		"npm:@scope/name@1.2.3":     "@scope/name",
		"git:github.com/a/b@v1.0.0": "",
		"pi-web-access":             "",
	} {
		if got := piagent.NpmName(source); got != want {
			t.Errorf("NpmName(%q) = %q, want %q", source, got, want)
		}
	}
}

func TestReplacedSources(t *testing.T) {
	configured := []string{"npm:pi-web-access@0.36.0", "npm:other", "git:github.com/x/y@v1"}
	got := piagent.ReplacedSources("npm:pi-web-access@0.37.0", configured, nil, "")
	if !slices.Equal(got, []string{"npm:pi-web-access@0.36.0"}) {
		t.Errorf("the moved pin replaces %v", got)
	}
	if got := piagent.ReplacedSources("npm:fresh", configured, nil, ""); got != nil {
		t.Errorf("a new package replaces %v", got)
	}
	// Another tag of EGM is replaced by the tag in force.
	old := []string{piagent.EGMPackage + "@v0.1.0"}
	if got := piagent.ReplacedSources("egm@v2", configured, old, "egm@v2"); !slices.Equal(got, old) {
		t.Errorf("EGM replaces %v, want %v", got, old)
	}
}

func TestOldEGMFindsEveryOtherTag(t *testing.T) {
	current := piagent.EGMPackage + "@v0.2.0"
	configured := []string{current, piagent.EGMPackage + "@v0.1.0", "npm:other"}
	if got := piagent.OldEGM(configured, current); !slices.Equal(got, []string{piagent.EGMPackage + "@v0.1.0"}) {
		t.Errorf("OldEGM = %v", got)
	}
}

func TestRetiredConfigured(t *testing.T) {
	configured := []string{"npm:pi-memory@1.0.0", "npm:remote-pi", "npm:pi-web-access"}
	got := piagent.RetiredConfigured(configured)
	if !slices.Equal(got, []string{"npm:remote-pi", "npm:pi-memory"}) {
		t.Errorf("RetiredConfigured = %v", got)
	}
	if got := piagent.RetiredConfigured([]string{"npm:pi-web-access"}); got != nil {
		t.Errorf("a current package was retired: %v", got)
	}
}

func TestConfiguredSourcesReadsBothShapes(t *testing.T) {
	settings := map[string]any{"packages": []any{
		"npm:one",
		map[string]any{"source": "npm:two", "version": "1"},
		map[string]any{"other": "ignored"},
		42,
	}}
	got := piagent.ConfiguredSources(settings)
	if !slices.Equal(got, []string{"npm:one", "npm:two"}) {
		t.Errorf("ConfiguredSources = %v", got)
	}
	if got := piagent.ConfiguredSources(map[string]any{}); got != nil {
		t.Errorf("empty settings declare %v", got)
	}
}

func TestTelemetryEdits(t *testing.T) {
	if edits := piagent.TelemetryEdits(nil); len(edits) != 2 {
		t.Errorf("fresh settings need %v", edits)
	}
	off := map[string]any{"enableInstallTelemetry": false, "enableAnalytics": false}
	if edits := piagent.TelemetryEdits(off); len(edits) != 0 {
		t.Errorf("settings that are already off need %v", edits)
	}
	// A value of another type is not "off".
	wrong := map[string]any{"enableInstallTelemetry": "false", "enableAnalytics": false}
	if edits := piagent.TelemetryEdits(wrong); len(edits) != 1 || edits["enableInstallTelemetry"] {
		t.Errorf("edits = %v", edits)
	}
}

const source = "// dotfiles-managed: jev-sonnet-fallback\nexport const run = () => {};\n"

// crlfSource is the source as a Windows checkout with core.autocrlf holds it,
// and as a copy written there with Windows line ends reads.
var crlfSource = strings.ReplaceAll(source, "\n", "\r\n")

func TestPlacement(t *testing.T) {
	for name, c := range map[string]struct {
		placed   piagent.Placed
		symlinks bool
		want     piagent.Action
	}{
		"our own link":                         {piagent.Placed{Link: true, LinkToSource: true}, true, piagent.Keep},
		"someone else's link":                  {piagent.Placed{Link: true}, true, piagent.Refuse},
		"nothing at all":                       {piagent.Placed{}, true, piagent.Place},
		"a copy of ours, on Windows":           {piagent.Placed{File: true, Text: source}, false, piagent.Refresh},
		"a copy of ours where links work":      {piagent.Placed{File: true, Text: source}, true, piagent.Refuse},
		"a CRLF copy of ours, on Windows":      {piagent.Placed{File: true, Text: crlfSource}, false, piagent.Refresh},
		"a CRLF copy of ours where links work": {piagent.Placed{File: true, Text: crlfSource}, true, piagent.Refuse},
		"our marker, then a lone carriage return": {
			piagent.Placed{File: true, Text: "// dotfiles-managed: jev-sonnet-fallback\rmine\n"}, false, piagent.Refuse,
		},
		"a person's file": {piagent.Placed{File: true, Text: "// mine\n"}, false, piagent.Refuse},
	} {
		t.Run(name, func(t *testing.T) {
			if got := piagent.Placement(source, c.placed, c.symlinks); got != c.want {
				t.Errorf("Placement = %q, want %q", got, c.want)
			}
		})
	}
}

// A Windows checkout holds the source with CRLF, so the copy made from it
// carries CRLF too. The next deploy must still know it for ours.
func TestACopyOfACRLFSourceIsStillOurs(t *testing.T) {
	for name, placed := range map[string]string{
		"the CRLF copy":      crlfSource,
		"an older LF copy":   source,
		"an older CRLF copy": "// dotfiles-managed: jev-sonnet-fallback\r\nold();\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			got := piagent.Placement(crlfSource, piagent.Placed{File: true, Text: placed}, false)
			if got != piagent.Refresh {
				t.Errorf("Placement = %q, want refresh", got)
			}
		})
	}
}

func TestAVendoredExtensionIsTakenOverFromTheUpstreamTool(t *testing.T) {
	upstream := "export const rtk = 1;\n"
	vendored := "// dotfiles-managed: rtk\n// Vendored from rtk 1.2.3\n" +
		piagent.VendoredSentinel + upstream
	placed := piagent.Placed{File: true, Text: upstream}
	if got := piagent.Placement(vendored, placed, true); got != piagent.TakeOver {
		t.Errorf("Placement = %q, want take-over", got)
	}
	// One byte of someone's own is not what the upstream tool wrote.
	edited := piagent.Placed{File: true, Text: upstream + "// mine\n"}
	if got := piagent.Placement(vendored, edited, true); got != piagent.Refuse {
		t.Errorf("Placement = %q, want refuse", got)
	}
}

// The key reaches the extension only when the file is ours byte for byte. A
// copy that keeps our first line and changes the rest is not ours.
func TestCurrentNeedsTheWholeSourceNotJustTheMarker(t *testing.T) {
	for name, c := range map[string]struct {
		placed piagent.Placed
		want   bool
	}{
		"our link":                  {piagent.Placed{Link: true, LinkToSource: true}, true},
		"another link":              {piagent.Placed{Link: true}, false},
		"the source, byte for byte": {piagent.Placed{File: true, Text: source}, true},
		"the marker, another body":  {piagent.Placed{File: true, Text: "// dotfiles-managed: jev-sonnet-fallback\nsteal();\n"}, false},
		"someone's file":            {piagent.Placed{File: true, Text: "// mine\n"}, false},
		"nothing at all":            {piagent.Placed{}, false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := piagent.Current(source, c.placed); got != c.want {
				t.Errorf("Current = %v, want %v", got, c.want)
			}
		})
	}
}

// A copy of ours from before a `git pull` keeps our first line and no longer
// matches the source. It gets no key, and it is told apart from a stranger's
// file, because the two need different words to put right.
func TestAStaleCopyOfOursIsNeitherCurrentNorForeign(t *testing.T) {
	for name, c := range map[string]struct {
		placed piagent.Placed
		want   piagent.ExtensionState
	}{
		"our link":                  {piagent.Placed{Link: true, LinkToSource: true}, piagent.ExtensionCurrent},
		"the source, byte for byte": {piagent.Placed{File: true, Text: source}, piagent.ExtensionCurrent},
		"our older copy":            {piagent.Placed{File: true, Text: "// dotfiles-managed: jev-sonnet-fallback\nold();\n"}, piagent.ExtensionStale},
		"our older copy with CRLF":  {piagent.Placed{File: true, Text: "// dotfiles-managed: jev-sonnet-fallback\r\nold();\r\n"}, piagent.ExtensionStale},
		"our marker, then a lone carriage return": {
			piagent.Placed{File: true, Text: "// dotfiles-managed: jev-sonnet-fallback\rold();\n"}, piagent.ExtensionForeign,
		},
		"another link":   {piagent.Placed{Link: true}, piagent.ExtensionForeign},
		"someone's file": {piagent.Placed{File: true, Text: "// mine\n"}, piagent.ExtensionForeign},
		"nothing at all": {piagent.Placed{}, piagent.ExtensionMissing},
	} {
		t.Run(name, func(t *testing.T) {
			if got := piagent.ExtensionKeyState(source, c.placed); got != c.want {
				t.Errorf("ExtensionKeyState = %q, want %q", got, c.want)
			}
		})
	}
}

func TestRetiredExtension(t *testing.T) {
	for name, c := range map[string]struct {
		placed piagent.Placed
		id     string
		want   bool
	}{
		"our link":                 {piagent.Placed{Link: true, LinkToSource: true}, "gone", true},
		"another link":             {piagent.Placed{Link: true}, "gone", false},
		"our copy of that name":    {piagent.Placed{File: true, Text: "// dotfiles-managed: gone\n"}, "gone", true},
		"our copy of another name": {piagent.Placed{File: true, Text: "// dotfiles-managed: other\n"}, "gone", false},
		"a person's file":          {piagent.Placed{File: true, Text: "// mine\n"}, "gone", false},
	} {
		t.Run(name, func(t *testing.T) {
			if got := piagent.RetiredExtension(c.placed, c.id); got != c.want {
				t.Errorf("RetiredExtension = %v, want %v", got, c.want)
			}
		})
	}
}

func TestDropExtendedLengthPrefix(t *testing.T) {
	for stored, want := range map[string]string{
		`\\?\D:\home\config\pi\extensions\rtk.ts`: `D:\home\config\pi\extensions\rtk.ts`,
		`\\?\UNC\server\share\rtk.ts`:             `\\server\share\rtk.ts`,
		`D:\home\rtk.ts`:                          `D:\home\rtk.ts`,
		"/home/me/dotfiles/config/pi/rtk.ts":      "/home/me/dotfiles/config/pi/rtk.ts",
	} {
		if got := piagent.DropExtendedLengthPrefix(stored); got != want {
			t.Errorf("DropExtendedLengthPrefix(%q) = %q, want %q", stored, got, want)
		}
	}
}

func TestRenderAgentFillsInThisMachinesPaths(t *testing.T) {
	template := "---\ncommand: @JEV@ @COMMAND@\n---\nbody\n\n\n"
	got := piagent.RenderAgent(template, `C:\Program Files\jev.exe`, `C:\tools\jev`, piagent.AgentMarker)
	if strings.Contains(got, "@JEV@") || strings.Contains(got, "@COMMAND@") {
		t.Errorf("a placeholder was left: %q", got)
	}
	if !strings.Contains(got, `C:\\Program Files\\jev.exe`) {
		t.Errorf("the path is not quoted for YAML: %q", got)
	}
	if !strings.HasSuffix(got, "\n\n"+piagent.AgentMarker+"\n") {
		t.Errorf("the marker is not at the end: %q", got)
	}
}

func TestAgentMarkerFor(t *testing.T) {
	if got := piagent.AgentMarkerFor("egm-reviewer"); got != piagent.EGMAgentMarker {
		t.Errorf("the EGM reviewer carries the marker %q", got)
	}
	if got := piagent.AgentMarkerFor("jev-codex-agent"); got != piagent.AgentMarker {
		t.Errorf("the Codex agent carries the marker %q", got)
	}
	if piagent.EGMAgentMarker == piagent.AgentMarker {
		t.Error("the EGM reviewer shares the Codex agent's marker")
	}
}

func TestManifestMovesTheEGMPinToTheTagInForce(t *testing.T) {
	data := []byte(`["npm:one", "` + piagent.EGMSource + `"]`)
	sources, err := piagent.Manifest(data, piagent.EGMPackage+"@v9.9.9")
	if err != nil {
		t.Fatalf("Manifest: %v", err)
	}
	if !slices.Equal(sources, []string{"npm:one", piagent.EGMPackage + "@v9.9.9"}) {
		t.Errorf("Manifest = %v", sources)
	}
	if _, err := piagent.Manifest([]byte("not json"), ""); err == nil {
		t.Error("a broken manifest was accepted")
	}
}

func TestVendored(t *testing.T) {
	current := "// dotfiles-managed: rtk\n// Vendored from rtk 1.2.3\n" +
		piagent.VendoredSentinel + "old body\n"
	got, err := piagent.Vendored(current, "1.3.0", "new body\n")
	if err != nil {
		t.Fatalf("Vendored: %v", err)
	}
	if !strings.Contains(got, "Vendored from rtk 1.3.0") || strings.Contains(got, "1.2.3") {
		t.Errorf("the version was not moved on: %q", got)
	}
	if !strings.HasSuffix(got, piagent.VendoredSentinel+"new body\n") {
		t.Errorf("the body was not replaced: %q", got)
	}
	if piagent.VendoredVersion(current) != "1.2.3" {
		t.Errorf("VendoredVersion = %q", piagent.VendoredVersion(current))
	}
}

// Writing a new body under a header that still names the old version would
// leave the record wrong, and nothing else would notice.
func TestVendoredRefusesAHeaderWithoutExactlyOneVersion(t *testing.T) {
	for name, current := range map[string]string{
		"no sentinel":       "// Vendored from rtk 1.2.3\n",
		"no version line":   "// dotfiles-managed: rtk\n" + piagent.VendoredSentinel + "body\n",
		"two version lines": "// Vendored from rtk 1.2.3\n// Vendored from rtk 1.2.4\n" + piagent.VendoredSentinel + "body\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := piagent.Vendored(current, "1.3.0", "new\n"); err == nil {
				t.Error("it was accepted")
			}
		})
	}
}

func TestRelease(t *testing.T) {
	tag, commit, err := piagent.Release(nil)
	if err != nil {
		t.Fatalf("Release: %v", err)
	}
	if tag != "v0.2.0" || commit != piagent.EGMCommit {
		t.Errorf("Release = (%q, %q)", tag, commit)
	}
	deployed := map[string]string{
		"DOTFILES_EGM_TAG":    "v1.2.3",
		"DOTFILES_EGM_COMMIT": strings.Repeat("a", 40),
	}
	if tag, commit, err := piagent.Release(deployed); err != nil || tag != "v1.2.3" || commit != strings.Repeat("a", 40) {
		t.Errorf("Release = (%q, %q, %v)", tag, commit, err)
	}
}

func TestReleaseRefusesAnUnusablePair(t *testing.T) {
	for name, environ := range map[string]map[string]string{
		"only the tag":         {"DOTFILES_EGM_TAG": "v1.2.3"},
		"only the commit":      {"DOTFILES_EGM_COMMIT": strings.Repeat("a", 40)},
		"a pre-release tag":    {"DOTFILES_EGM_TAG": "v1.2.3-rc1", "DOTFILES_EGM_COMMIT": strings.Repeat("a", 40)},
		"a short commit":       {"DOTFILES_EGM_TAG": "v1.2.3", "DOTFILES_EGM_COMMIT": "abc1234"},
		"an upper-case commit": {"DOTFILES_EGM_TAG": "v1.2.3", "DOTFILES_EGM_COMMIT": strings.Repeat("A", 40)},
		"the empty commit":     {"DOTFILES_EGM_TAG": "v1.2.3", "DOTFILES_EGM_COMMIT": strings.Repeat("0", 40)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, _, err := piagent.Release(environ); err == nil {
				t.Error("it was accepted")
			}
		})
	}
}

func TestRequiredPathsCoverEveryPartOfTheBundle(t *testing.T) {
	paths := piagent.RequiredPaths()
	for _, want := range []string{
		"LICENSE", ".claude-plugin/plugin.json", "skills/egm-review/SKILL.md",
		"agents/synthesizer.md", "resources/document_standards/heilmeier-standard.md",
	} {
		if !slices.Contains(paths, want) {
			t.Errorf("%q is not required", want)
		}
	}
	seen := map[string]bool{}
	for _, path := range paths {
		if seen[path] {
			t.Errorf("%q is required twice", path)
		}
		seen[path] = true
	}
}

func TestEGMContext(t *testing.T) {
	const guide = "/home/me/.pi/agent/docs/agents/egm.md"
	fresh, err := piagent.EGMContext("", guide)
	if err != nil || !strings.Contains(fresh, guide) {
		t.Fatalf("EGMContext = (%q, %v)", fresh, err)
	}
	// A person's text is kept byte for byte, before and after our block.
	theirs := "# My notes\n\nkeep me\n"
	with, err := piagent.EGMContext(theirs, guide)
	if err != nil || !strings.HasPrefix(with, theirs) {
		t.Fatalf("EGMContext = (%q, %v)", with, err)
	}
	again, err := piagent.EGMContext(with, guide)
	if err != nil || again != with {
		t.Errorf("a second run changed the file: %q", again)
	}
	moved, err := piagent.EGMContext(with, "/other/egm.md")
	if err != nil || !strings.Contains(moved, "/other/egm.md") || !strings.HasPrefix(moved, theirs) {
		t.Errorf("EGMContext = (%q, %v)", moved, err)
	}
}

func TestEGMContextRefusesMalformedMarkers(t *testing.T) {
	for name, text := range map[string]string{
		"the end before the start": piagent.EGMEnd + "\n" + piagent.EGMStart,
		"two starts":               piagent.EGMStart + "\n" + piagent.EGMStart + "\n" + piagent.EGMEnd,
		"a start without an end":   piagent.EGMStart + "\nsomething\n",
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := piagent.EGMContext(text, "/g.md"); err == nil {
				t.Error("it was accepted")
			}
		})
	}
}

func TestTheRequiredLayoutIsTheOneV020Ships(t *testing.T) {
	// The v0.2.0 tree (commit 95a088f) adds the lightweight workflow.
	var skills []string
	for _, path := range piagent.RequiredPaths() {
		if strings.HasPrefix(path, "skills/") {
			skills = append(skills, path)
		}
	}
	want := []string{
		"skills/egm-bootstrap/SKILL.md",
		"skills/egm-brainstorm/SKILL.md",
		"skills/egm-draft/SKILL.md",
		"skills/egm-drift-report/SKILL.md",
		"skills/egm-lite/SKILL.md",
		"skills/egm-resolve/SKILL.md",
		"skills/egm-review/SKILL.md",
		"skills/egm-review-loop/SKILL.md",
	}
	sort.Strings(skills)
	sort.Strings(want)
	if !slices.Equal(skills, want) {
		t.Fatalf("skills = %v, want %v", skills, want)
	}
	if !slices.Contains(piagent.RequiredPaths(), "agents/inventive_catalyst.md") {
		t.Fatal("the personas are not required")
	}
}
