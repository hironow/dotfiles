package rules

import "testing"

func TestGoModuleFloor(t *testing.T) {
	const alternate = "tools/foo/alternate-go.mod"
	base := func() Inputs {
		return Inputs{goMods: map[string]any{
			"tools/one/go.mod": "module one\n\ngo 1.27\n",
			alternate:          "module two\n\ngo 1.27.4\n",
		}}
	}
	setAlt := func(value any) func(Inputs) {
		return func(in Inputs) { in[goMods].(map[string]any)[alternate] = value }
	}
	runCases(t, goModuleFloor(), base, []ruleCase{
		{"older alternate module", setAlt("go 1.26.9\n"), "at least 1.27"},
		{"release candidate", setAlt("go 1.27rc1\n"), "stable numeric"},
		{"no directive", setAlt("module two\n"), "stable numeric"},
		{"deleted alternate module", setAlt(nil), "missing from the worktree"},
		{"no modules", func(in Inputs) { clear(in[goMods].(map[string]any)) }, "no tracked Go modules"},
	})
}

func TestGoFormatterConfig(t *testing.T) {
	base := func() Inputs {
		return Inputs{
			golangciRoot: map[string]any{
				"version":    "2",
				"formatters": map[string]any{"enable": []any{"gofumpt"}},
				"linters":    map[string]any{"settings": map[string]any{}},
			},
			golangciYAML: map[string]any{golangciRoot: "version: '2'\n"},
			golangciYML:  map[string]any{},
		}
	}
	cfg := func(in Inputs) map[string]any { return in[golangciRoot].(map[string]any) }
	runCases(t, goFormatterConfig(), base, []ruleCase{
		{"old config", func(in Inputs) { cfg(in)["version"] = "1" }, "version 2"},
		{"no formatters", func(in Inputs) { delete(cfg(in), "formatters") }, "only gofumpt"},
		{"another enabled formatter", func(in Inputs) { set(cfg(in), []any{"gofumpt", "gofmt"}, "formatters", "enable") }, "only gofumpt"},
		{"goimports outside formatters", func(in Inputs) { set(cfg(in), []any{"goimports"}, "linters", "enable") }, "goimports must not"},
		{"goimports settings key", func(in Inputs) { set(cfg(in), map[string]any{}, "linters", "settings", "goimports") }, "goimports must not"},
		{"nested yaml", func(in Inputs) { in[golangciYAML].(map[string]any)["tools/one/.golangci.yaml"] = "" }, "extra config"},
		{"indexed yml not on disk", func(in Inputs) { in[golangciYML].(map[string]any)["tools/one/.golangci.yml"] = nil }, "extra config"},
	})
}
