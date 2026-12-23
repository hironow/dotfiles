package rules

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// mcpNodeRunner: the agent host starts MCP servers itself, outside the Bash
// tool, so neither the command guard nor the Bash permissions see an npx there.
func mcpNodeRunner() Rule {
	// The MCP client configs this repository deploys. An example config in a
	// submodule or a document starts nothing, so none is discovered.
	inputs := []Input{
		{Path: ".mcp.json", Format: JSON},
		{Path: ".gemini/settings.json", Format: JSON},
		{Path: ".zed/settings.json", Format: JSON},
		{Path: "config/mcporter.json", Format: JSON},
		{Path: ".codex/config.toml", Format: TOML},
	}
	// Claude, Gemini and mcporter; Zed; VS Code; Codex.
	serverTables := []string{"mcpServers", "context_servers", "servers", "mcp_servers"}
	const id = "mcp-node-runner"
	return Rule{
		ID:     id,
		Why:    "no MCP client config launches Node tooling through npm, npx, pnpm or yarn: Node is bun-only (ADR 0027)",
		Inputs: inputs,
		check: func(in Inputs) []Finding {
			var out []Finding
			for _, input := range inputs {
				r := &report{rule: id, path: input.Path}
				for _, key := range serverTables {
					servers, _ := table(in[input.Path], key)
					for _, name := range slices.Sorted(maps.Keys(servers)) {
						command, _ := str(servers[name], "command")
						if runner := bannedNodeRunner(command, onlyStrings(servers[name], "args")); runner != "" {
							r.add("MCP server %s launches Node through %s; use bunx, or run the server binary directly", name, runner)
						}
					}
				}
				out = append(out, r.out...)
			}
			return out
		},
	}
}

// onlyStrings is the strings in the list at the key; any other item is left out.
func onlyStrings(v any, key string) []string {
	got, _ := at(v, key)
	items, _ := got.([]any)
	var out []string
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// bannedNodeRunner names the Node package manager a command line runs, or ""
// when it runs none. It looks through the wrappers a config can really use:
// env and sudo prefixes, corepack, mise exec, and a shell's -c script.
func bannedNodeRunner(command string, args []string) string {
	base := command[strings.LastIndexByte(command, '/')+1:]
	switch base {
	case "npm", "npx", "pnpm", "pnpx", "yarn", "yarnpkg":
		return base
	case "corepack":
		return corepackManager(args)
	case "env", "sudo", "time", "nohup", "command":
		assignment := regexp.MustCompile(`^[A-Za-z_]\w*=`)
		return bannedNodeCommand(args[prefixLen(args, func(arg string) bool {
			return strings.HasPrefix(arg, "-") || assignment.MatchString(arg)
		}):])
	case "mise":
		separator := slices.Index(args, "--")
		if separator >= 0 && (slices.Contains(args, "exec") || slices.Contains(args, "x")) {
			return bannedNodeCommand(args[separator+1:])
		}
	case "bash", "sh", "zsh", "dash", "ksh":
		runner := regexp.MustCompile(`(?:^|[\s;&|()])(npm|npx|pnpm|pnpx|yarn|yarnpkg)(?:[\s;&|()]|$)`)
		if flag := slices.Index(args, "-c"); flag >= 0 && flag+1 < len(args) {
			if m := runner.FindStringSubmatch(args[flag+1]); m != nil {
				return m[1]
			}
		}
	}
	return ""
}

func bannedNodeCommand(argv []string) string {
	if len(argv) == 0 {
		return ""
	}
	return bannedNodeRunner(argv[0], argv[1:])
}

// corepackManager is the package manager corepack runs: its first argument
// that is not a flag, without the version.
func corepackManager(args []string) string {
	rest := args[prefixLen(args, func(arg string) bool { return strings.HasPrefix(arg, "-") }):]
	if len(rest) == 0 {
		return ""
	}
	name, _, _ := strings.Cut(rest[0], "@")
	switch name {
	case "npm", "pnpm", "yarn":
		return name
	}
	return ""
}

// prefixLen counts the leading items the predicate accepts.
func prefixLen(items []string, accept func(string) bool) int {
	for i, item := range items {
		if !accept(item) {
			return i
		}
	}
	return len(items)
}
