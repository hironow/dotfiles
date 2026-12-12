package rules

import (
	"regexp"
	"strings"
)

func workflowActionPins() Rule {
	actionSHA := regexp.MustCompile(`^[^@[:space:]]+/[^@[:space:]]+@[0-9a-f]{40}$`)
	actionVersion := regexp.MustCompile(`^v[0-9]+\.[0-9]+\.[0-9]+$`)
	const id = "workflow-action-pinned-to-a-full-sha"
	const path = ".github/workflows/*.yaml"
	return Rule{ID: id, Why: "each remote action or reusable workflow has an immutable ref and a readable version label", Inputs: []Input{{Path: path, Format: WorkflowUses, Glob: true}}, check: func(in Inputs) []Finding {
		r := &report{rule: id, path: path}
		files, _ := in[path].(map[string]any)
		for file, value := range files {
			rows, _ := value.([]any)
			for _, row := range rows {
				m, _ := row.(map[string]any)
				ref, _ := m["action"].(string)
				version, _ := m["version"].(string)
				if version == "" && m["line"] == m["parentLine"] {
					version, _ = m["flowVersion"].(string)
				}
				if strings.HasPrefix(ref, "./") || strings.HasPrefix(ref, "docker://") {
					continue
				}
				if !actionSHA.MatchString(ref) || !actionVersion.MatchString(strings.TrimSpace(version)) {
					r.addAt(file, "pin %q to a full SHA with a # vX.Y.Z comment", ref)
				}
			}
		}
		return r.out
	}}
}
