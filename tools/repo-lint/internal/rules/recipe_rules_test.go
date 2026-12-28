package rules

import (
	"slices"
	"strings"
	"testing"
)

// What just 1.60.0 runs: it joins a continued line of a plain recipe, a comment
// too, and gives a script to the shell as it is.
func TestRecipeCommandsAreWhatTheShellRuns(t *testing.T) {
	const body = "    # skip \\\n    exit 0\n\n    echo a \\\n    b # c\n    echo 'a\\n b'  \n"
	joined := []string{"echo a b", `echo 'a\n b'`}
	script := []string{"exit 0", "echo a     b", `echo 'a\n b'`}
	for _, c := range []struct {
		name, recipe string
		want         []string
	}{
		{"plain", "x:\n", joined},
		{"a script", "[script]\nx:\n", script},
		{"a script for an interpreter", "[script(\"bash\")]\n[private]\nx:\n", script},
		{"a script in a list", "[no-cd, script]\nx:\n", script},
		{"a script behind a doc", "[doc('a')] # it's quiet\n[script]\n[group('b')]\nx:\n", script},
		{"a shebang", "x:\n    #!/usr/bin/env bash\n", script},
		{"a doc that names a script", "[doc('a, script, b')]\nx:\n", joined},
		{"the script is the recipe above", "[script]\ny:\n    a\n\nx:\n", joined},
		{"no such recipe", "[script]\ny:\n", nil},
	} {
		if got := recipeCommands(c.recipe+body, "x"); !slices.Equal(got, c.want) {
			t.Errorf("%s: commands = %q, want %q", c.name, got, c.want)
		}
	}
}

func TestJustfileShellSafetyRequiresForwardedArguments(t *testing.T) {
	in := Inputs{justfilePath: safeJustfile, templateJustfile: safeTemplate}
	for _, path := range []string{justfilePath, templateJustfile} {
		edit(path, `exec /usr/bin/bash "$0" "$@"`, `exec /usr/bin/bash "$0"`)(in)
	}
	if got := justfileShellSafety().Check(in); len(got) != 1 || got[0].Path != justfilePath {
		t.Errorf("interpreter without argument forwarding: %v", got)
	}
}

func TestJustfileBunOnlyIgnoresDocsAndComments(t *testing.T) {
	text := "# yarn run is an example, not a recipe\n[doc('Summarize yarn run usage')]\nsummary:\n    echo ready"
	if got := justfileBunOnly().Check(Inputs{justfilePath: text}); len(got) != 0 {
		t.Errorf("non-command mentions: %v", got)
	}
}

func TestGcloudFactsFirstRecipeSharesFilter(t *testing.T) {
	text := "\ndump:\n    {{ GCLOUD_INSTALLED }}\n\nadd-gcloud host:\n    {{ GCLOUD_INSTALLED }}\n\n" +
		`GCLOUD_INSTALLED := 'list ` + gcloudFilter + `'`
	r := &report{}
	gcloudFacts(r, factFiles{just: text})
	if len(r.out) != 0 {
		t.Errorf("both recipes use the shared filter: %v", r.out)
	}
}

func TestEmuFmtFactsRequiresGoFormatter(t *testing.T) {
	r := &report{}
	emuFmtFacts(r, factFiles{just: "emu-fmt:\n    ruff format ."})
	if len(r.out) == 0 {
		t.Error("no finding for an emulator formatter that skips Go")
	}
}

func TestServerFactsAcceptsLocalhostAndIgnoresUnrelatedGoTools(t *testing.T) {
	text := `site-serve:
    go run ./tools/simple-server -host localhost -dir site
preview:
    go run ./tools/simple-server -host 127.0.0.1 -dir site
count:
    go run ./tools/word-count -dir .`
	r := &report{}
	serverFacts(r, factFiles{just: text})
	if len(r.out) != 0 {
		t.Errorf("loopback servers and an unrelated tool: %v", r.out)
	}
}

func TestParseRecipesFirstLineMetadata(t *testing.T) {
	for _, tc := range []struct{ first, attr, doc string }{
		{"[group('test')]", "[group('test')]", ""},
		{"# List tasks", "", "List tasks"},
	} {
		recs := parseRecipes(tc.first + "\ntasks:")
		if len(recs) != 1 || strings.Join(recs[0].attrs, "\n") != tc.attr || recs[0].doc != tc.doc {
			t.Errorf("metadata for %q = %+v", tc.first, recs)
		}
	}
}

func TestRecipeAttributesContiguousLines(t *testing.T) {
	for _, prefix := range []string{"", "# availability [platform]\n"} {
		attrs, ok := recipeAttributes(prefix+"[windows]\ntasks:", "tasks")
		if !ok || !slices.Equal(attrs, []string{"[windows]"}) {
			t.Errorf("attributes with prefix %q = %q, %v", prefix, attrs, ok)
		}
	}
}

func TestShellCommandLinesPreservesLiteralText(t *testing.T) {
	text := "# note \\\n" + `    echo 'a  b\'   tail`
	want := []string{`echo 'a  b\' tail`}
	if got := shellCommandLines(text); !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
	}
}
