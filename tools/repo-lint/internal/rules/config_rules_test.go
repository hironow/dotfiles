package rules

import (
	"slices"
	"strings"
	"testing"
)

func TestLessComparesMissingVersionComponentsAsZero(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{{"1.2", "1.2.1", true}, {"1.2.1", "1.2", false}, {"1.2", "1.2.0", false}} {
		if got := less(c.a, c.b); got != c.want {
			t.Errorf("less(%q, %q) = %t, want %t", c.a, c.b, got, c.want)
		}
	}
}

func TestCAIncidentFloorsReportsTheMismatchedToolchainPin(t *testing.T) {
	in := caInputs()
	const pin = "1.88.2"
	in[featureInstall] = `RUSTUP_VERSION="1.29.2"` + "\n" + `RUST_TOOLCHAIN="` + pin + `"`
	for _, f := range findingsOf(t, caIncidentFloors(), in) {
		if f.Path == featureInstall && strings.Contains(f.Message, pin) {
			return
		}
	}
	t.Errorf("no finding identified the feature's mismatched pin %s", pin)
}

func TestCommandLinesKeepsTheOpeningLineOfAQuotedArgument(t *testing.T) {
	const opening = "echo label#1 'first"
	got := commandLines(opening + "\nsecond'\n")
	if !slices.Equal(got, []string{opening}) {
		t.Errorf("command lines = %q, want only %q", got, opening)
	}
}

func TestEmulatorA2ABuildReadsTheGlobalArgumentDefault(t *testing.T) {
	pin := strings.Repeat("a", 40)
	in := emulatorInputs()
	set(in[emuCompose], map[string]any{"build": map[string]any{
		"context": "./a2a-inspector", "args": map[string]any{"A2A_INSPECTOR_REF": "${A2A_INSPECTOR_REF:-" + pin + "}"},
	}}, "services", "a2a-inspector")
	stagePin := strings.Repeat("b", 40)
	in[a2aDockerfile] = "ARG A2A_INSPECTOR_REF=" + pin + "\nFROM docker.io/library/python:3.12-slim\nARG A2A_INSPECTOR_REF=" + stagePin
	if got := findingsOf(t, emulatorA2ABuild(), in); len(got) != 0 {
		t.Errorf("a stage-local declaration changed the global pin: %v", got)
	}
}

func TestEmulatorTestInvocationRequiresTheSelectedTests(t *testing.T) {
	if emulatorTestInvocation("pytest tests/helpers", "pytest tests/help") {
		t.Error("accepted a different test selection with a common prefix")
	}
}

func TestJSRecipesCheckTheIntendedCommandAndPackage(t *testing.T) {
	for _, c := range []struct {
		rule   Rule
		recipe string
	}{
		{jsTypeCheckNotWeakened(), "js-typecheck:\n    bun run other --no-script\n"},
		{piExtensionsTypeOnlyImports(), "js-build:\n    grep -q preview bundle.js\n"},
	} {
		t.Run(c.rule.ID, func(t *testing.T) {
			in := jsInputs()
			in[justfilePath] = c.recipe
			got := findingsOf(t, c.rule, in)
			if len(got) != 1 || got[0].Path != justfilePath {
				t.Errorf("want a recipe finding, got %v", got)
			}
		})
	}
}

func TestOxlintStrictRequiresMoreThanTwentyReasonCharacters(t *testing.T) {
	for _, n := range []int{20, 21} {
		in := jsInputs()
		entry := `"rules": {` + "\n// " + strings.Repeat("x", n) + "\n" + `"eqeqeq": "off",`
		in[oxlintPath] = oxlintDocument(strings.Replace(oxlintText, `"rules": {`, entry, 1))
		got := findingsOf(t, oxlintStrict(), in)
		if (len(got) == 0) != (n > 20) {
			t.Errorf("%d-character reason: findings %v", n, got)
		}
	}
}

func TestDropShellCommentPreservesHashesInsideWordsAndQuotes(t *testing.T) {
	const args = "echo label#1\t\"a # b\"\t"
	if got := dropShellComment(args + "# note"); got != args {
		t.Errorf("command before comment = %q, want %q", got, args)
	}
}

func TestPrekConfidentialityGuardsReportsMissingHooks(t *testing.T) {
	in := prekInputs()
	set(in[precommitPath], []any{}, "repos")
	got := findingsOf(t, prekConfidentialityGuards(), in)
	if len(got) != 2 {
		t.Errorf("want a finding for each missing guard, got %v", got)
	}
}

func TestTemplatePrekCheckOnlyAcceptsExplicitFilenamePassing(t *testing.T) {
	in := templateInputs()
	templateHook(in, "ruff-check")["pass_filenames"] = true
	if got := findingsOf(t, templatePrekCheckOnly(), in); len(got) != 0 {
		t.Errorf("explicitly passing staged filenames: %v", got)
	}
}

func TestSkillOverridesChecksEntriesAndOnlyLooksUpBareNames(t *testing.T) {
	for _, c := range []struct {
		name    string
		entries map[string]any
		want    int
	}{
		{"no entries", map[string]any{}, 0},
		{"known bare name and plugin skill", map[string]any{"ui-sdk": "off", "sample:format": "off"}, 1},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := settingsInputs()
			const profile = ".claude/settings.profiles/sample.json"
			in[settingsProfiles].(map[string]any)[profile] = map[string]any{"settings": map[string]any{"skillOverrides": c.entries}}
			got := findingsOf(t, skillOverrides(), in)
			if len(got) != c.want || len(got) > 0 && got[0].Path != profile {
				t.Errorf("want %d profile findings, got %v", c.want, got)
			}
		})
	}
}

func TestSharedNetworkRequiresTheDefaultToBeTheOnlyNetwork(t *testing.T) {
	in := telemetryCompose()
	set(in, map[string]any{}, "networks", "extra")
	if sharedNetwork(in) {
		t.Error("accepted an extra network alongside the shared default")
	}
}
