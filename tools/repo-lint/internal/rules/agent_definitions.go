package rules

import (
	"maps"
	"path"
	"slices"
	"strings"
)

const agentMarkdown = "agents/*.md"

// TOMLSibling names the Codex twin the shell must look up. The pairing is
// lexical only — whether the file exists is the loader's concern. The
// extension handling matches pathlib.with_suffix: leading dots belong to the
// filename, not the extension, when nothing else precedes the suffix.
func TOMLSibling(rel string) string {
	base := path.Base(rel)
	if ext := path.Ext(base); strings.Trim(strings.TrimSuffix(base, ext), ".") != "" {
		rel = strings.TrimSuffix(rel, ext)
	}
	return rel + ".toml"
}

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
		check: func(in Inputs) []Finding {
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
