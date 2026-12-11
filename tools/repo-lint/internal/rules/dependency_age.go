package rules

import (
	"maps"
	"slices"
	"strings"
)

const uvProjects = "**/*pyproject.toml"

func dependencyAgePolicy() Rule {
	// These exceptions are for dedicated CLI installs, not for project dependencies.
	cliAgeVersions := map[string]string{
		"vp":                                  "latest",
		"markdownlint-cli2":                   "latest",
		"npm:portless":                        "0.17.0",
		"npm:@informalsystems/quint":          "0.33.0",
		"npm:@openai/codex":                   "latest",
		"npm:@anthropic-ai/claude-code":       "latest",
		"npm:@github/copilot":                 "latest",
		"npm:@earendil-works/pi-coding-agent": "latest",
		"npm:@playwright/cli":                 "latest",
		"npm:cf":                              "1.0.0-beta.30",
		"npm:resend-cli":                      "latest",
		"npm:@stripe/cli":                     "latest",
		"npm:@dataform/cli":                   "latest",
		"pypi:podman-compose":                 "1.6.0",
		"pypi:google-colab-cli":               "0.8.0",
		"pypi:headroom-ai":                    "0.41.0",
	}
	const id = "dependency-age-policy"
	return Rule{
		ID:  id,
		Why: "dedicated CLI age exceptions stay scoped and every uv project keeps its seven-day quarantine",
		Inputs: []Input{
			{Path: hostConfig, Format: TOML},
			{Path: uvProjects, Format: TOML, Glob: true, IncludeMissing: true},
		},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: hostConfig}
			for _, name := range slices.Sorted(maps.Keys(cliAgeVersions)) {
				checkCLIAge(r, in, name, cliAgeVersions[name])
			}
			checkProjectAge(r, in)
			return r.out
		},
	}
}

func checkCLIAge(r *report, in Inputs, name, version string) {
	spec, ok := table(in[hostConfig], "tools", name)
	if !ok {
		r.add("%s must declare a dedicated mise tool table", name)
		return
	}
	if got, _ := str(spec, "version"); got != version {
		r.add("%s version must be %q", name, version)
	}
	flag, want := "bun_args", []string{"--minimum-release-age=0"}
	if strings.HasPrefix(name, "pypi:") {
		flag, want = "uvx_args", []string{"--python", "3.13", "--exclude-newer", "0d"}
	} else if _, ok := spec["npm_args"]; ok {
		r.add("%s must not set npm_args; mise installs it through Bun", name)
	}
	raw, _ := str(spec, flag)
	if args, ok := splitCLIArgs(raw); !ok || !slices.Equal(args, want) {
		r.add("%s %s must supply exactly %s", name, flag, strings.Join(want, " "))
	}
	switch name {
	case "pypi:google-colab-cli":
		if !slices.Equal(strs(spec, "os"), []string{"linux", "macos"}) {
			r.add("%s os must be [linux, macos]", name)
		}
	case "pypi:headroom-ai":
		if extras, _ := str(spec, "extras"); extras != "proxy,code" {
			r.add("%s extras must be proxy,code", name)
		}
	}
}

func checkProjectAge(r *report, in Inputs) {
	projects, _ := in[uvProjects].(map[string]any)
	if len(projects) == 0 {
		r.addAt(uvProjects, "no tracked uv projects to check")
	}
	for _, name := range slices.Sorted(maps.Keys(projects)) {
		project := projects[name]
		if age, _ := str(project, "tool", "uv", "exclude-newer"); age != "7 days" {
			r.addAt(name, "[tool.uv] exclude-newer must be \"7 days\"")
		}
		if overrides, exists := at(project, "tool", "uv", "exclude-newer-package"); exists {
			pkgs, ok := overrides.(map[string]any)
			if !ok {
				r.addAt(name, "[tool.uv] exclude-newer-package must be a table")
			} else if bypass, ok := pkgs["pytest"].(bool); ok && !bypass {
				r.addAt(name, "pytest must not bypass the quarantine with exclude-newer-package = false")
			}
		}
	}
}

// splitCLIArgs preserves the previous shlex.split contract for mise option
// strings: POSIX quotes and escapes, but no comments, expansion or execution.
func splitCLIArgs(raw string) ([]string, bool) {
	var words []string
	var word strings.Builder
	var quote byte
	started := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"'):
			quote, started = c, true
		case quote == 0 && (c == ' ' || c == '\t' || c == '\r' || c == '\n'):
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		case c == '\\' && quote != '\'':
			i++
			if i == len(raw) {
				return nil, false
			}
			next := raw[i]
			if quote == '"' && next != '"' && next != '\\' {
				word.WriteByte(c)
			}
			word.WriteByte(next)
			started = true
		default:
			word.WriteByte(c)
			started = true
		}
	}
	if quote != 0 {
		return nil, false
	}
	if started {
		words = append(words, word.String())
	}
	return words, true
}
