package rules

import (
	"strings"
	"testing"
)

func TestJustfileUVQuarantineCoverage(t *testing.T) {
	const command = "@{{ UV_RUN }} scripts/check_uv_exclude_newer.py pyproject.toml nested/alternate.pyproject.toml"
	const lint = "lint:\n    " + command
	const check = "check-except-go:\n    " + command
	const standalone = "check-uv-exclude-newer:\n    " + command
	base := func() Inputs {
		return Inputs{
			justfilePath: strings.Join([]string{lint, check, standalone}, "\n\n") + "\n",
			uvProjects: map[string]any{
				"pyproject.toml":                  map[string]any{},
				"nested/alternate.pyproject.toml": map[string]any{},
			},
		}
	}
	replace := func(old, new string) func(Inputs) {
		return func(in Inputs) {
			in[justfilePath] = strings.Replace(in[justfilePath].(string), old, new, 1)
		}
	}
	runCases(t, justfileUVQuarantineCoverage(), base, []ruleCase{
		{"no projects", func(in Inputs) { in[uvProjects] = map[string]any{} }, "no tracked uv projects"},
		{"new alternate project", func(in Inputs) { in[uvProjects].(map[string]any)["nested/deep/new.pyproject.toml"] = map[string]any{} }, "nested/deep/new.pyproject.toml"},
		{"missing check leg", replace(check, ""), "check-except-go must run"},
		{"missing lint leg", replace(lint, "lint:\n    @echo ok"), "lint must run"},
		{"commented standalone leg", replace(standalone, "check-uv-exclude-newer:\n    # "+command), "check-uv-exclude-newer must run"},
		{"echoed command does not count", replace(lint, "lint:\n    @echo '"+command+"'"), "lint must run"},
		{"omitted project", replace(check, strings.TrimSuffix(check, " nested/alternate.pyproject.toml")), "missing nested/alternate.pyproject.toml"},
		{"extra project", replace(standalone, standalone+" untracked/pyproject.toml"), "unexpected untracked/pyproject.toml"},
		{"duplicate project", replace(lint, lint+" pyproject.toml"), "duplicate pyproject.toml"},
		{"duplicate route", replace(lint, lint+"\n    "+command), "lint must run the checker once"},
		{"optional checker failure", replace(lint, strings.Replace(lint, "@{{", "@-{{", 1)), "direct UV_RUN call"},
		{"guarded command", replace(lint, "lint:\n    false && "+strings.TrimPrefix(command, "@")), "direct UV_RUN call"},
		{"ignored shell failure", replace(lint, lint+" || true"), "literal project paths"},
		{"unreviewed flag", replace(lint, lint+" --now=2000-01-01"), "literal project paths"},
		{"shell substitution", replace(lint, lint+" $extra"), "literal project paths"},
		{"wrong uv runner", replace(check, strings.Replace(check, "UV_RUN", "UV_RUN_SCRIPT", 1)), "direct UV_RUN call"},
		{"extra partial invocation", replace(standalone, standalone+"\n\nother:\n    @{{ UV_RUN }} scripts/check_uv_exclude_newer.py pyproject.toml"), "other is missing"},
	})
	t.Run("formatting, comments and order", func(t *testing.T) {
		in := base()
		replace(check, "check-except-go:\n    # "+command+"\n"+
			"    @echo 'UV check uses scripts/check_uv_exclude_newer.py'\n"+
			"    {{  UV_RUN  }} scripts/check_uv_exclude_newer.py nested/alternate.pyproject.toml\tpyproject.toml # all projects")(in)
		if got := findingsOf(t, justfileUVQuarantineCoverage(), in); len(got) != 0 {
			t.Fatalf("valid invocation rejected: %v", got)
		}
	})
}

func TestQuarantineRecipeCallsIgnoresNonRecipeLines(t *testing.T) {
	if got := quarantineRecipeCalls("!not-a-recipe\n"); len(got) != 0 {
		t.Fatalf("non-recipe line: %v", got)
	}
}
