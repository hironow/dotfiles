package rules

import (
	"maps"
	"slices"
	"strings"
	"time"
)

const uvProjects = "**/*pyproject.toml"

func dependencyAgePolicy(now time.Time) Rule {
	// These exceptions are for dedicated CLI installs, not for project dependencies.
	cliAgeVersions := map[string]string{
		"vp":                                  "latest",
		"markdownlint-cli2":                   "latest",
		"npm:portless":                        "0.19.0",
		"npm:@informalsystems/quint":          "0.35.0",
		"npm:@openai/codex":                   "latest",
		"npm:@anthropic-ai/claude-code":       "latest",
		"npm:@github/copilot":                 "latest",
		"npm:@earendil-works/pi-coding-agent": "latest",
		"npm:@playwright/cli":                 "latest",
		"npm:cf":                              "latest",
		"npm:resend-cli":                      "latest",
		"npm:@stripe/cli":                     "latest",
		"npm:@dataform/cli":                   "latest",
		"pypi:podman-compose":                 "1.6.0",
		"pypi:google-colab-cli":               "latest",
		"pypi:headroom-ai":                    "0.46.0",
	}
	const id = "dependency-age-policy"
	return Rule{
		ID:  id,
		Why: "dedicated CLI age exceptions stay scoped, every uv project keeps its seven-day quarantine, and no package cutoff outlives it",
		Inputs: []Input{
			{Path: hostConfig, Format: TOML},
			{Path: uvProjects, Format: TOML, Glob: true, IncludeMissing: true},
		},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: hostConfig}
			for _, name := range slices.Sorted(maps.Keys(cliAgeVersions)) {
				checkCLIAge(r, in, name, cliAgeVersions[name])
			}
			checkProjectAge(r, in, now)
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

func checkProjectAge(r *report, in Inputs, now time.Time) {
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
			for _, pkg := range slices.Sorted(maps.Keys(pkgs)) {
				checkPackageCutoff(r, name, pkg, pkgs[pkg], now)
			}
		}
	}
}

// checkPackageCutoff: a cutoff lets one young release through. Once that
// release leaves the quarantine, the entry only freezes the package, and later
// updates silently do nothing.
func checkPackageCutoff(r *report, project, pkg string, raw any, now time.Time) {
	const quarantine = 7 * 24 * time.Hour
	if exempt, ok := raw.(bool); ok && !exempt {
		return // an exact pin that skips the quarantine; it has no cutoff
	}
	text, ok := raw.(string)
	if !ok {
		r.addAt(project, "exclude-newer-package value of `%s` must be a timestamp or false", pkg)
		return
	}
	cutoff, ok := uvCutoff(strings.TrimSpace(text))
	if !ok {
		r.addAt(project, "cannot read the exclude-newer-package cutoff %q of `%s`", text, pkg)
		return
	}
	if age := now.Sub(cutoff); age > quarantine {
		r.addAt(project, "exclude-newer-package `%s` cutoff %s is %d days old, so its release has left the quarantine: delete the entry and run `uv lock`",
			pkg, cutoff.Format(time.DateOnly), int(age/(24*time.Hour)))
	}
}

// uvCutoff reads an RFC 3339 timestamp, or a date as its midnight in UTC.
func uvCutoff(text string) (time.Time, bool) {
	for _, layout := range []string{time.DateOnly, time.RFC3339} {
		if at, err := time.Parse(layout, text); err == nil {
			return at.UTC(), true
		}
	}
	return time.Time{}, false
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
