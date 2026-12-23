package rules

import (
	"slices"
	"testing"
	"time"
)

// policyNow is the instant the tests of time-dependent rules run at.
func policyNow() time.Time { return time.Date(2026, 9, 8, 12, 0, 0, 0, time.UTC) }

func TestDependencyAgePolicy(t *testing.T) {
	const project = "nested/alternate.pyproject.toml"
	const bunArgs = "'--minimum-release-age=0'"
	const uvxArgs = `--python "3.13" --exclude-newer 0d`
	obj := func(fields ...any) map[string]any {
		m := make(map[string]any, len(fields)/2)
		for i := 0; i < len(fields); i += 2 {
			m[fields[i].(string)] = fields[i+1]
		}
		return m
	}
	base := func() Inputs {
		bun := func(v string) any { return obj("version", v, "bun_args", bunArgs) }
		return Inputs{
			hostConfig: obj("tools", obj(
				"vp", bun("latest"), "markdownlint-cli2", bun("latest"), "npm:portless", bun("0.19.0"),
				"npm:@informalsystems/quint", bun("0.35.0"), "npm:@openai/codex", bun("latest"),
				"npm:@anthropic-ai/claude-code", bun("latest"), "npm:@github/copilot", bun("latest"),
				"npm:@earendil-works/pi-coding-agent", bun("latest"), "npm:@playwright/cli", bun("latest"),
				"npm:cf", bun("latest"), "npm:resend-cli", bun("latest"), "npm:@stripe/cli", bun("latest"),
				"npm:@dataform/cli", bun("latest"),
				"pypi:podman-compose", obj("version", "1.6.0", "uvx_args", uvxArgs),
				"pypi:google-colab-cli", obj("version", "latest", "uvx_args", uvxArgs, "os", []any{"linux", "macos"}),
				"pypi:headroom-ai", obj("version", "0.46.0", "uvx_args", uvxArgs, "extras", "proxy,code"),
			)),
			uvProjects: obj(
				"pyproject.toml", obj("tool", obj("uv", obj("exclude-newer", "7 days"))),
				project, obj("tool", obj("uv", obj("exclude-newer", "7 days", "exclude-newer-package", obj("pytest", "2026-09-04", "ruff", false)))),
			),
		}
	}
	tool := func(name, key string, value any) func(Inputs) {
		return func(in Inputs) { set(in[hostConfig], value, "tools", name, key) }
	}
	projectOption := func(key string, value any) func(Inputs) {
		return func(in Inputs) { set(in[uvProjects], value, project, "tool", "uv", key) }
	}
	cutoff := func(raw any) func(Inputs) {
		return projectOption("exclude-newer-package", obj("ruff", false, "mlflow", raw))
	}
	runCases(t, dependencyAgePolicy(policyNow()), base, []ruleCase{
		{"missing tool", func(in Inputs) { set(in[hostConfig], nil, "tools", "vp") }, "vp must declare"},
		{"version", tool("npm:portless", "version", "latest"), "npm:portless version"},
		{"wrong Bun cooldown", tool("npm:@stripe/cli", "bun_args", "--minimum-release-age=7"), "npm:@stripe/cli bun_args"},
		{"npm backend option", tool("vp", "npm_args", ""), "vp must not set npm_args"},
		{"wrong Python", tool("pypi:podman-compose", "uvx_args", "--python 3.12 --exclude-newer 0d"), "pypi:podman-compose uvx_args"},
		{"reordered args", tool("pypi:headroom-ai", "uvx_args", "--exclude-newer 0d --python 3.13"), "pypi:headroom-ai uvx_args"},
		{"extra arg", tool("pypi:google-colab-cli", "uvx_args", uvxArgs+" --quiet"), "pypi:google-colab-cli uvx_args"},
		{"Colab OS", tool("pypi:google-colab-cli", "os", []any{"linux", "macos", "windows"}), "pypi:google-colab-cli os"},
		{"Headroom extras", tool("pypi:headroom-ai", "extras", "proxy"), "pypi:headroom-ai extras"},
		{"no tracked projects", func(in Inputs) { in[uvProjects] = obj() }, "no tracked uv projects"},
		{"missing tracked project", func(in Inputs) { in[uvProjects].(map[string]any)[project] = nil }, "exclude-newer must be"},
		{"absent quarantine", projectOption("exclude-newer", nil), "exclude-newer must be"},
		{"short quarantine", projectOption("exclude-newer", "1 day"), "exclude-newer must be"},
		{"pytest exemption", projectOption("exclude-newer-package", obj("pytest", false)), "pytest must not bypass"},
		{"malformed overrides", projectOption("exclude-newer-package", "pytest"), "exclude-newer-package must be a table"},
		{"expired cutoff", cutoff("2026-08-30T00:00:00Z"), "`mlflow` cutoff 2026-08-30 is 9 days old"},
		{"a second past the quarantine", cutoff("2026-09-01T11:59:59Z"), "`mlflow` cutoff 2026-09-01 is 7 days old"},
		{"expired date", cutoff("2026-08-01"), "`mlflow` cutoff 2026-08-01 is 38 days old"},
		{"expired cutoff in another zone", cutoff("2026-09-01T20:59:59+09:00"), "`mlflow` cutoff 2026-09-01 is 7 days old"},
		{"unreadable cutoff", cutoff("soon"), "cannot read the exclude-newer-package cutoff \"soon\" of `mlflow`"},
		{"cutoff is a number", cutoff(float64(20260904)), "exclude-newer-package value of `mlflow` must be a timestamp"},
		{"cutoff is true", cutoff(true), "exclude-newer-package value of `mlflow` must be a timestamp"},
	})
}

func TestDependencyAgePolicyKeepsACutoffInsideTheQuarantine(t *testing.T) {
	for _, raw := range []string{"2026-09-01T12:00:00Z", "2026-09-01T21:00:00+09:00", "2026-09-04T06:00:00.5Z", " 2026-09-04 ", "2026-09-06"} {
		t.Run(raw, func(t *testing.T) {
			r := &report{}
			checkPackageCutoff(r, "pyproject.toml", "mlflow", raw, policyNow())
			if len(r.out) != 0 {
				t.Errorf("findings = %v, want none", r.out)
			}
		})
	}
}

func TestSplitCLIArgs(t *testing.T) {
	// Expected results taken from Python shlex.split(posix=True, comments=False).
	for _, tc := range []struct {
		name, raw string
		want      []string
		ok        bool
	}{
		{"plain", "--python\t3.13\r\n--exclude-newer 0d", []string{"--python", "3.13", "--exclude-newer", "0d"}, true},
		{"concatenation", `'--ex'clude-"newer" 0\d`, []string{"--exclude-newer", "0d"}, true},
		{"empty tokens", `'' "" 'x '"y"`, []string{"", "", "x y"}, true},
		{"literal punctuation", `# tag "\$a\q" 'a\b' "\"\\"`, []string{"#", "tag", `\$a\q`, `a\b`, `"\`}, true},
		{"unicode space", "\u00a0second", []string{"\u00a0second"}, true},
		{"newline escape", "x\\\ny", []string{"x\ny"}, true},
		{"no argv", " \t\n", nil, true},
		{"open single quote", `'arg`, nil, false},
		{"open double quote", `"arg`, nil, false},
		{"trailing backslash", `arg\`, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got, ok := splitCLIArgs(tc.raw); ok != tc.ok || !slices.Equal(got, tc.want) {
				t.Errorf("splitCLIArgs(%q) = %q, %t; want %q, %t", tc.raw, got, ok, tc.want, tc.ok)
			}
		})
	}
}
