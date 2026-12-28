package rules

import (
	"slices"
	"strings"
	"testing"
)

func TestJustCommandsAreWhatJustHandsToTheShell(t *testing.T) {
	text := "  # note\n\n    echo ready  \n    echo a \\\n\t  b # c\n    # note \\\n    echo lost\n    echo 'a\\n b'\n"
	if got, want := justCommands(text), []string{"echo ready", "echo a b", `echo 'a\n b'`}; !slices.Equal(got, want) {
		t.Errorf("commands = %q, want %q", got, want)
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
