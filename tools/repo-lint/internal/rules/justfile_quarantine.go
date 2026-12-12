package rules

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

const quarantineScript = "scripts/check_uv_exclude_newer.py"

func justfileUVQuarantineCoverage() Rule {
	quarantineRecipes := []string{"lint", "check-except-go", "check-uv-exclude-newer"}
	const id = "justfile-uv-quarantine-coverage"
	return Rule{
		ID:  id,
		Why: "the uv cutoff expiration check covers every tracked project in every gate that dispatches it",
		Inputs: []Input{
			{Path: justfilePath, Format: Text},
			{Path: uvProjects, Format: TOML, Glob: true, IncludeMissing: true},
		},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: justfilePath}
			projects, _ := in[uvProjects].(map[string]any)
			if len(projects) == 0 {
				r.add("no tracked uv projects to compare with the checker arguments")
			}
			text, _ := in[justfilePath].(string)
			calls := quarantineRecipeCalls(text)
			for _, recipe := range quarantineRecipes {
				switch len(calls[recipe]) {
				case 0:
					r.add("%s must run %s", recipe, quarantineScript)
				case 1:
				default:
					r.add("%s must run the checker once", recipe)
				}
			}
			for _, recipe := range slices.Sorted(maps.Keys(calls)) {
				for _, call := range calls[recipe] {
					checkQuarantineCall(r, recipe, call, projects)
				}
			}
			return r.out
		},
	}
}

// Find candidate invocations only in recipe bodies. The command grammar is
// deliberately narrower than shell; a similar-looking line is not proof the
// checker runs with the right dispatch or arguments.
func quarantineRecipeCalls(text string) map[string][]string {
	// Ignore an echo with only literal arguments, not an echo wrapping
	// another command or doing command substitution.
	literalEcho := regexp.MustCompile("^@? *echo(?: +(?:'[^']*'|\"[^\"$`\\\\]*\"|[A-Za-z0-9_./-]+))+$")

	notRecipeHeader := newNotRecipeHeader()

	recipeName := newRecipeName()

	bodies := map[string][]string{}
	name := ""
	for line := range strings.SplitSeq(text, "\n") {
		if unindented(line) {
			name = ""
			if !notRecipeHeader.MatchString(line) {
				if m := recipeName.FindStringSubmatch(line); m != nil && gateHeader(m[1]).MatchString(strings.TrimPrefix(line, "@")) {
					name = m[1]
				}
			}
			continue
		}
		if name != "" {
			bodies[name] = append(bodies[name], line)
		}
	}
	calls := map[string][]string{}
	for recipe, body := range bodies {
		joined := strings.Join(body, "\n")
		if !strings.Contains(joined, quarantineScript) {
			continue
		}
		for _, line := range shellCommandLines(joined) {
			if strings.Contains(line, quarantineScript) && !literalEcho.MatchString(line) {
				calls[recipe] = append(calls[recipe], line)
			}
		}
	}
	return calls
}

func checkQuarantineCall(r *report, recipe, line string, projects map[string]any) {
	quarantineCall := regexp.MustCompile(`^@? *\{\{ *UV_RUN *\}\} +(?:\./)?` + regexp.QuoteMeta(quarantineScript) + `(?: (.*))?$`)

	quarantinePath := regexp.MustCompile(`^[A-Za-z0-9_.][A-Za-z0-9_./-]*$`)

	m := quarantineCall.FindStringSubmatch(line)
	if m == nil {
		r.add("%s must use a direct UV_RUN call to %s", recipe, quarantineScript)
		return
	}
	seen := map[string]bool{}
	for _, arg := range strings.Fields(m[1]) {
		if !quarantinePath.MatchString(arg) {
			r.add("%s must pass only literal project paths to %s", recipe, quarantineScript)
			return
		}
		if seen[arg] {
			r.add("%s passes duplicate %s to the checker", recipe, arg)
		}
		if _, ok := projects[arg]; !ok {
			r.add("%s passes unexpected %s to the checker", recipe, arg)
		}
		seen[arg] = true
	}
	for _, path := range slices.Sorted(maps.Keys(projects)) {
		if !seen[path] {
			r.add("%s is missing %s from the checker arguments", recipe, path)
		}
	}
}
