package rules

import (
	"path"
	"regexp"
	"strings"
)

const (
	reviewDir   = "plugins/autoreview/"
	reviewSkill = reviewDir + "skills/review-loop/SKILL.md"
	reviewAgent = reviewDir + "agents/reviewer.md"
	reviewRefs  = reviewDir + "skills/review-loop/references/*.md"
)

func reviewBundleReference() Rule {
	skillReference := regexp.MustCompile(`\]\((references/[^()\s#]+\.md)\)`)
	reviewerReference := regexp.MustCompile(`\$\{CLAUDE_PLUGIN_ROOT\}/([^"\s]+\.md)"`)
	const id = "autoreview-bundled-decision-reference"
	return Rule{ID: id, Why: "the review-loop link and reviewer read must lead to the same reference shipped inside the plugin", Inputs: []Input{{Path: reviewSkill, Format: Text}, {Path: reviewAgent, Format: Text}, {Path: reviewRefs, Format: Text, Glob: true, IncludeMissing: true}}, check: func(in Inputs) []Finding {
		r := &report{rule: id, path: reviewSkill}
		skill, _ := in[reviewSkill].(string)
		agent, _ := in[reviewAgent].(string)
		refs, _ := in[reviewRefs].(map[string]any)
		links := skillReference.FindAllStringSubmatch(skill, -1)
		reads := reviewerReference.FindAllStringSubmatch(agent, -1)
		read := map[string]bool{}
		for _, m := range reads {
			read[path.Join(reviewDir, m[1])] = true
		}
		shared := false
		for _, m := range links {
			target := path.Join(path.Dir(reviewSkill), m[1])
			body, _ := refs[target].(string)
			if strings.TrimSpace(body) == "" {
				r.add("reference not shipped or empty: %s", m[1])
				continue
			}
			if read[target] {
				shared = true
			}
		}
		if !shared {
			r.addAt(reviewAgent, "reviewer and skill have no shared packaged decision reference")
		}
		return r.out
	}}
}
