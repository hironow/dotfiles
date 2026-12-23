package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/repo-lint/fake"
	"github.com/hironow/dotfiles/tools/repo-lint/internal/rules"
)

func importRule(t *testing.T) rules.Rule {
	t.Helper()
	for _, r := range rules.All("linux", time.Time{}) {
		if r.ID == "repo-claude-md-imports-agents" {
			return r
		}
	}
	t.Fatal("missing rule")
	return rules.Rule{}
}

func runWith(t *testing.T, src fake.Source, args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := run(args, &stdout, &stderr, src, []rules.Rule{importRule(t)})
	return code, stdout.String(), stderr.String()
}

func TestRunPassesWhenEveryRuleHolds(t *testing.T) {
	code, out, _ := runWith(t, fake.Source{"CLAUDE.md": "@AGENTS.md", "AGENTS.md": ""})
	if code != 0 || out != "" {
		t.Fatalf("exit %d, stdout %q; want 0 and nothing", code, out)
	}
}

func TestRunPrintsEachFindingAndFails(t *testing.T) {
	code, out, _ := runWith(t, fake.Source{"CLAUDE.md": "other", "AGENTS.md": ""})
	if code != 1 || out != "CLAUDE.md: repo-claude-md-imports-agents: CLAUDE.md must import the repository rules with a line `@AGENTS.md`\n" {
		t.Fatalf("exit %d, stdout %q; want 1 and the finding", code, out)
	}
}

func TestRunStopsWhenAnInputCannotBeRead(t *testing.T) {
	code, out, errOut := runWith(t, fake.Source{})
	if code != 2 || out != "" || !strings.Contains(errOut, "CLAUDE.md") {
		t.Fatalf("exit %d, stdout %q, stderr %q; want 2 naming a.toml", code, out, errOut)
	}
}

func TestOxlintCommandDistinguishesMissingAndMalformed(t *testing.T) {
	root := t.TempDir()
	var selected []rules.Rule
	for _, r := range rules.All("linux", time.Time{}) {
		if r.ID == "oxlint-strict" {
			selected = append(selected, r)
		}
	}
	if len(selected) != 1 {
		t.Fatal("missing oxlint rule")
	}
	var out, diagnostics bytes.Buffer
	check := func() int { return run([]string{"--root", root}, &out, &diagnostics, nil, selected) }
	if code := check(); code != 2 || out.Len() != 0 || !strings.Contains(diagnostics.String(), ".oxlintrc.json") {
		t.Fatalf("missing: %d, stdout %q, stderr %q", code, out.String(), diagnostics.String())
	}
	diagnostics.Reset()
	if err := os.WriteFile(filepath.Join(root, ".oxlintrc.json"), []byte(`{"options":}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := check(); code != 1 || diagnostics.Len() != 0 || !strings.Contains(out.String(), ".oxlintrc.json: oxlint-strict: cannot decode .oxlintrc.json: decode JSONC:") {
		t.Fatalf("malformed: %d, stdout %q, stderr %q", code, out.String(), diagnostics.String())
	}
}

func TestCorpusCommandSeparatesFindingsFromReadFailures(t *testing.T) {
	root := t.TempDir()
	var selected []rules.Rule
	for _, r := range rules.All("linux", time.Time{}) {
		if r.ID == "corpus-difference-facts" {
			selected = append(selected, r)
		}
	}
	if len(selected) != 1 {
		t.Fatal("missing corpus rule")
	}
	var out, diag bytes.Buffer
	check := func() int { return run([]string{"--root", root}, &out, &diag, nil, selected) }
	if code := check(); code != 2 || out.Len() != 0 || !strings.Contains(diag.String(), "corpus_binary_only.json") {
		t.Fatalf("missing: %d %q %q", code, out.String(), diag.String())
	}
	diag.Reset()
	// A malformed input elsewhere does not turn a missing input into a
	// finding: an unreadable file still stops the command with exit 2.
	for _, in := range selected[0].Inputs {
		if strings.HasSuffix(in.Path, "formatter.jsonl") {
			continue
		}
		writeCorpusInput(t, root, in, `{"runs":[]} !`)
	}
	if code := check(); code != 2 || out.Len() != 0 || !strings.Contains(diag.String(), "formatter.jsonl") {
		t.Fatalf("missing JSONL: %d %q %q", code, out.String(), diag.String())
	}
	diag.Reset()
	for _, in := range selected[0].Inputs {
		data := `{}`
		if strings.HasSuffix(in.Path, "files-guard.jsonl") {
			data = `{"bsd":{"runs":[]},"gnu":{"runs":[]}}`
		} else if strings.HasSuffix(in.Path, "payloads.jsonl") {
			data = `{"runs":[]} !`
		}
		writeCorpusInput(t, root, in, data)
	}
	if code := check(); code != 1 || diag.Len() != 0 || !strings.Contains(out.String(), "payloads.jsonl:1: expected exactly one JSON value") {
		t.Fatalf("malformed: %d %q %q", code, out.String(), diag.String())
	}
}

func writeCorpusInput(t *testing.T, root string, in rules.Input, jsonl string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(in.Path))
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	data := ""
	switch in.Format {
	case rules.CorpusKeys:
		data = "{}"
	case rules.CorpusJSONL:
		data = jsonl
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestListNamesEveryRuleAndWhy(t *testing.T) {
	code, out, _ := runWith(t, fake.Source{}, "--list")
	if code != 0 || out != "repo-claude-md-imports-agents\tCLAUDE.md imports AGENTS.md, where this repository\x27s rules live\n" {
		t.Fatalf("exit %d, stdout %q", code, out)
	}
}
