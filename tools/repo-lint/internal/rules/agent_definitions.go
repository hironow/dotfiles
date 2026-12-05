package rules

import (
	"maps"
	"slices"
)

const agentMarkdown = "agents/*.md"

// AgentPair is the decoded Markdown definition and its optional TOML sibling.
type AgentPair struct {
	Header  any
	Body    string
	Twin    string
	Codex   any
	HasTwin bool
}

func agentDefinitionsInSync() Rule {
	const id = "agent-definitions-in-sync"
	return Rule{
		ID:     id,
		Why:    "the Markdown and Codex definitions of each agent agree on its name, description and instructions",
		Inputs: []Input{{Path: agentMarkdown, Format: AgentDefinitionPair, FilesystemGlob: true}},
		Check: func(in Inputs) []Finding {
			r := &report{rule: id, path: agentMarkdown}
			files, _ := in[agentMarkdown].(map[string]any)
			if len(files) == 0 {
				r.add("no Markdown agent definitions to compare")
			}
			for _, name := range slices.Sorted(maps.Keys(files)) {
				pair, ok := files[name].(AgentPair)
				if !ok {
					r.addAt(name, "could not read the agent pair")
					continue
				}
				checkAgentPair(r, name, pair)
			}
			return r.out
		},
	}
}

func checkAgentPair(r *report, name string, pair AgentPair) {
	if !pair.HasTwin {
		r.addAt(name, "missing Codex definition %s", pair.Twin)
		return
	}
	for _, field := range []struct {
		key  string
		trim bool
	}{
		{"name", false},
		{"description", true},
		{"developer_instructions", true},
	} {
		want, ok := pair.Body, true
		if field.key != "developer_instructions" {
			want, ok = str(pair.Header, field.key)
		}
		if !ok {
			r.addAt(name, "front matter %s must be a string", field.key)
			continue
		}
		got, ok := str(pair.Codex, field.key)
		if !ok {
			r.addAt(pair.Twin, "%s must be a string", field.key)
			continue
		}
		if field.trim {
			want, got = pyStrip(want), pyStrip(got)
		}
		if got != want {
			r.addAt(pair.Twin, "%s differs from %s", field.key, name)
		}
	}
}
