package rules

import (
	"strings"
	"testing"
)

func mcpInputs() Inputs {
	server := func(command string, args ...any) map[string]any {
		return map[string]any{"docs": map[string]any{"command": command, "args": args}}
	}
	return Inputs{
		".mcp.json":             map[string]any{"mcpServers": server("bunx", "pkg")},
		".gemini/settings.json": map[string]any{"mcpServers": map[string]any{}},
		".zed/settings.json":    map[string]any{"context_servers": server("uvx", "pkg")},
		"config/mcporter.json":  map[string]any{},
		".codex/config.toml":    map[string]any{"mcp_servers": server("node", "server.js")},
	}
}

func TestMCPNodeRunnerReadsEveryClientSchema(t *testing.T) {
	launch := func(path, key, command string) func(Inputs) {
		return func(in Inputs) {
			in[path] = map[string]any{key: map[string]any{"s": map[string]any{"command": command, "args": []any{"-y", "pkg"}}}}
		}
	}
	runCases(t, mcpNodeRunner(), mcpInputs, []ruleCase{
		{"Claude", launch(".mcp.json", "mcpServers", "npx"), "MCP server s launches Node through npx"},
		{"Gemini", launch(".gemini/settings.json", "mcpServers", "yarn"), "through yarn"},
		{"Zed", launch(".zed/settings.json", "context_servers", "npx"), "through npx"},
		{"VS Code", launch("config/mcporter.json", "servers", "pnpm"), "through pnpm"},
		{"Codex", launch(".codex/config.toml", "mcp_servers", "npm"), "through npm"},
	})
}

func TestMCPNodeRunnerNamesTheFileAndEveryServerInOrder(t *testing.T) {
	in := mcpInputs()
	npx := map[string]any{"command": "npx"}
	in[".mcp.json"] = map[string]any{"mcpServers": map[string]any{"b": npx, "a": npx, "ok": map[string]any{"command": "bunx"}}}
	found := findingsOf(t, mcpNodeRunner(), in)
	if len(found) != 2 {
		t.Fatalf("findings = %v, want one for each of a and b", found)
	}
	for i, server := range []string{"a", "b"} {
		if found[i].Path != ".mcp.json" || !strings.Contains(found[i].Message, "MCP server "+server+" ") {
			t.Errorf("finding %d = %v, want server %s of .mcp.json", i, found[i], server)
		}
	}
}

func TestMCPNodeRunnerSkipsShapesThatLaunchNothing(t *testing.T) {
	for _, c := range []struct {
		name   string
		config any
	}{
		{"not a table", []any{"npx"}},
		{"servers is not a table", map[string]any{"mcpServers": "npx"}},
		{"a server is not a table", map[string]any{"mcpServers": map[string]any{"s": "npx"}}},
		{"a remote server has no command", map[string]any{"mcpServers": map[string]any{"s": map[string]any{"url": "https://npx.example"}}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			in := mcpInputs()
			in[".mcp.json"] = c.config
			if found := findingsOf(t, mcpNodeRunner(), in); len(found) != 0 {
				t.Errorf("findings = %v, want none", found)
			}
		})
	}
}

func TestBannedNodeRunner(t *testing.T) {
	for _, c := range []struct {
		name    string
		command string
		args    []string
		want    string
	}{
		{"npm", "npm", nil, "npm"},
		{"npx", "npx", nil, "npx"},
		{"pnpm", "pnpm", nil, "pnpm"},
		{"pnpx", "pnpx", nil, "pnpx"},
		{"yarn", "yarn", nil, "yarn"},
		{"yarnpkg", "yarnpkg", nil, "yarnpkg"},
		{"absolute path", "/opt/homebrew/bin/npx", nil, "npx"},
		{"no command", "", []string{"npx"}, ""},
		{"bunx", "bunx", []string{"start"}, ""},
		{"bun x", "bun", []string{"x", "npx"}, ""},
		{"node", "node", []string{"start"}, ""},
		{"uv", "uv", []string{"start"}, ""},
		{"deno", "deno", []string{"start"}, ""},
		{"docker", "docker", []string{"start"}, ""},

		{"corepack version", "corepack", []string{"pnpm@9", "dlx", "x"}, "pnpm"},
		{"corepack flag first", "corepack", []string{"--quiet", "yarn"}, "yarn"},
		{"corepack own command", "corepack", []string{"enable", "npm"}, ""},
		{"corepack npx is not one of its managers", "corepack", []string{"npx"}, ""},
		{"corepack alone", "corepack", nil, ""},

		{"env assignment", "env", []string{"FOO=1", "npx", "pkg"}, "npx"},
		{"env flag", "env", []string{"-i", "_B2=x", "npm"}, "npm"},
		{"env argument is not an assignment", "env", []string{"1FOO=1", "npx"}, ""},
		{"env alone", "env", []string{"FOO=1"}, ""},
		{"nested wrappers", "sudo", []string{"nohup", "time", "command", "env", "A=1", "yarn"}, "yarn"},

		{"mise exec", "mise", []string{"exec", "--", "npx", "p"}, "npx"},
		{"mise x with a tool", "mise", []string{"x", "node@24", "--", "env", "npm"}, "npm"},
		{"mise exec of bun", "mise", []string{"exec", "--", "bunx"}, ""},
		{"mise exec with nothing to run", "mise", []string{"exec", "--"}, ""},
		{"mise exec without the separator", "mise", []string{"exec", "npx"}, ""},
		{"mise with the separator first", "mise", []string{"--", "npx", "x"}, "npx"},
		{"mise run is not exec", "mise", []string{"run", "--", "npx"}, ""},

		{"shell script", "bash", []string{"-c", "npx -y pkg"}, "npx"},
		{"shell script after a separator", "/bin/sh", []string{"-c", "cd x&&yarnpkg"}, "yarnpkg"},
		{"subshell", "zsh", []string{"-e", "-c", "(pnpm)"}, "pnpm"},
		{"a longer word is not a runner", "bash", []string{"-c", "npxx my-npm npm-run"}, ""},
		{"shell without a script", "bash", []string{"-c"}, ""},
		{"shell file", "bash", []string{"npx"}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := bannedNodeRunner(c.command, c.args); got != c.want {
				t.Errorf("bannedNodeRunner(%q, %q) = %q, want %q", c.command, c.args, got, c.want)
			}
		})
	}
}

func TestMCPNodeRunnerIgnoresArgumentsThatAreNotStrings(t *testing.T) {
	in := mcpInputs()
	in[".mcp.json"] = map[string]any{"mcpServers": map[string]any{"s": map[string]any{"command": "env", "args": []any{float64(1), "npx"}}}}
	if found := findingsOf(t, mcpNodeRunner(), in); len(found) != 1 {
		t.Errorf("findings = %v, want the npx after the skipped number", found)
	}
}
