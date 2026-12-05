package load

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/repo-lint/internal/rules"
)

func TestFilesReadsOnlyCorrespondingAgentTOML(t *testing.T) {
	root := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REPO_LINT_FAKE_YQ", "1")
	files := Files{Root: root, YQ: self}
	const header = "name: agent\ndescription: |\n  An agent.\n"
	const body = "\n## Instructions\n\n---\n\n```md\n---\n```\nAfter the fence.\n"
	md := "---\r\n" + strings.ReplaceAll(header, "\n", "\r\n") + "---\r\n" + strings.ReplaceAll(body, "\n", "\r")
	write(t, root, "agents/worker.md", md)
	write(t, root, "agents/worker.toml", "name = 'agent'\n")
	write(t, root, "agents/unpaired.toml", "[invalid\n")
	write(t, root, "agents/missing.md", md)
	write(t, root, "agents/directory.md", md)
	if err := os.Mkdir(filepath.Join(root, "agents", "directory.toml"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, root, "agents/nested/ignored.md", "not an agent\n")
	in := rules.Input{Path: "agents/*.md", Format: rules.AgentDefinitionPair, FilesystemGlob: true}
	decoded, err := files.Load(in)
	if err != nil {
		t.Fatal(err)
	}
	pairs := decoded.(map[string]any)
	if len(pairs) != 3 {
		t.Fatalf("loaded %d agents, want 3", len(pairs))
	}
	worker := pairs["agents/worker.md"].(rules.AgentPair)
	if worker.Body != body || !worker.HasTwin || worker.Twin != "agents/worker.toml" {
		t.Fatalf("incorrect worker pair: %+v", worker)
	}
	metadata := worker.Header.(map[string]any)
	if metadata["stdin"] != header || !reflect.DeepEqual(metadata["args"], []any{"-p", "yaml", "-o", "json", ".", "-"}) {
		t.Fatalf("only normalized front matter may be passed to the YAML decoder: %#v", metadata)
	}
	if args := worker.Codex.(map[string]any)["args"]; !reflect.DeepEqual(args, []any{"-p", "toml", "-o", "json", ".", filepath.Join(root, "agents", "worker.toml")}) {
		t.Fatalf("TOML decoder must be called for the actual twin: %v", args)
	}
	for _, stem := range []string{"missing", "directory"} {
		pair := pairs["agents/"+stem+".md"].(rules.AgentPair)
		if pair.HasTwin || pair.Twin != "agents/"+stem+".toml" {
			t.Errorf("incorrect result for %s: %+v", stem, pair)
		}
	}
}

func TestAgentTwinSuffixAndVolumeLookup(t *testing.T) {
	root := t.TempDir()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REPO_LINT_FAKE_YQ", "1")
	files := Files{Root: root, YQ: self}
	for _, tc := range []struct{ md, actual, lookup string }{
		{".md", ".md.toml", ".md.toml"},
		{"..md", "..md.toml", "..md.toml"},
		{".worker.md", ".worker.toml", ".worker.toml"},
		{"worker.md", "Worker.toml", "worker.toml"},
	} {
		t.Run(tc.md, func(t *testing.T) {
			markdown := "agents/" + tc.md
			twin := "agents/" + tc.lookup
			write(t, root, markdown, "---\nname: worker\n---\nInstructions.\n")
			write(t, root, "agents/"+tc.actual, "name = 'worker'\n")
			_, statErr := os.Stat(filepath.Join(root, filepath.FromSlash(twin)))
			if statErr != nil && !os.IsNotExist(statErr) {
				t.Fatal(statErr)
			}
			decoded, err := files.Load(rules.Input{Path: markdown, Format: rules.AgentDefinitionPair})
			if err != nil {
				t.Fatal(err)
			}
			pair := decoded.(rules.AgentPair)
			if pair.Twin != twin || pair.HasTwin != (statErr == nil) {
				t.Fatalf("pair must use the actual filesystem resolution for %s: %+v", twin, pair)
			}
		})
	}
}

func TestAgentFrontMatterRejectsMalformedBoundaries(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)
	t.Setenv("HOME", t.TempDir())
	// Even if the decoder would accept the text, Markdown needs both fences.
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("REPO_LINT_FAKE_YQ", "1")
	files := Files{Root: root, YQ: self}
	const md = "agents/worker.md"
	for _, text := range []string{
		"no front matter\n", "---\nname: worker\nnot---\n", "---\n---\n# no header\n", "---\nname: \xff\n---\n",
	} {
		write(t, root, md, text)
		_, err := files.Load(rules.Input{Path: md, Format: rules.AgentDefinitionPair})
		if err == nil || !strings.Contains(err.Error(), md) {
			t.Fatalf("malformed input must fail closed with the filename, got %v", err)
		}
	}
}
