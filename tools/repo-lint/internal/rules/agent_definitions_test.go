package rules

import "testing"

func TestAgentDefinitionsInSync(t *testing.T) {
	const md = "agents/worker.md"
	const toml = "agents/worker.toml"
	const body = "# Worker\n\n```text\nexample\n```\n\n---\nMore instructions."
	base := func() Inputs {
		return Inputs{agentMarkdown: map[string]any{md: AgentPair{
			Header:  map[string]any{"name": "worker", "description": "\n A worker.\n"},
			Body:    "\n" + body + "\n",
			Twin:    toml,
			Codex:   map[string]any{"name": "worker", "description": "A worker.", "developer_instructions": body},
			HasTwin: true,
		}}}
	}
	change := func(fn func(*AgentPair)) func(Inputs) {
		return func(in Inputs) {
			files := in[agentMarkdown].(map[string]any)
			pair := files[md].(AgentPair)
			fn(&pair)
			files[md] = pair
		}
	}
	runCases(t, agentDefinitionsInSync(), base, []ruleCase{
		{"no Markdown agents", func(in Inputs) { in[agentMarkdown] = map[string]any{} }, "no Markdown"},
		{"missing twin", change(func(p *AgentPair) { p.HasTwin = false }), toml},
		{"name drift", change(func(p *AgentPair) { p.Codex.(map[string]any)["name"] = "worker " }), "name differs"},
		{"description drift", change(func(p *AgentPair) { p.Codex.(map[string]any)["description"] = "A different description." }), "description differs"},
		{"instructions after horizontal rule drift", change(func(p *AgentPair) { p.Codex.(map[string]any)["developer_instructions"] = body + " More." }), "developer_instructions differs"},
		{"mandatory header entry missing", change(func(p *AgentPair) { delete(p.Header.(map[string]any), "description") }), "description must be a string"},
		{"mandatory TOML entry has wrong type", change(func(p *AgentPair) { p.Codex.(map[string]any)["developer_instructions"] = 0 }), "developer_instructions must be a string"},
	})
}

func TestTOMLSiblingLexicalPairing(t *testing.T) {
	for rel, want := range map[string]string{
		"agents/test-generator.md": "agents/test-generator.toml",
		"agents/.worker.md":        "agents/.worker.toml",
		"agents/worker..md":        "agents/worker..toml",
		"agents/a.b.md":            "agents/a.b.toml",
		"agents/no-ext":            "agents/no-ext.toml",
		"nested/dir/x.MD":          "nested/dir/x.toml",
	} {
		if got := TOMLSibling(rel); got != want {
			t.Fatalf("TOMLSibling(%q) = %q, want %q", rel, got, want)
		}
	}
}
