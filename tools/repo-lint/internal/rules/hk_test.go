package rules

import (
	"slices"
	"strings"
	"testing"
)

const (
	gateFlags     = "--require-list --min-tokens 11"
	rootHKFixture = `amends "hk:/Config.pkl"

min_hk_version = "2.16.0"

local excluded = Regex(#"^(emulator/|gcloud/|protocols/|skills/|/private/|output/|node_modules/|\.venv/|tools/rttm/\.venv/)"#)

steps {
  ["forbidden-tokens-staged"] {
    allow_binary = true
    allow_symlinks = true
    shell = "sh -o errexit -c"
    check = #"DOTFILES_CLI_CWD="$PWD" mise exec -- go -C tools/forbidden-tokens run -exec "bash ../../scripts/just_cli_cwd.sh" . staged --require-list --min-tokens 11"#
  }
  ["check-yaml"] {
    depends = "forbidden-tokens-staged"
    exclude = excluded
    glob = List("*.yaml", "*.yml")
    shell = "sh -o errexit -c"
    check = #"for f in {{files}}; do yq ea -o=yaml -p=yaml -e '[.] | length <= 1' -- "$f" > /dev/null || exit 1; done"#
  }
  ["check-toml"] {
    depends = "forbidden-tokens-staged"
    exclude = excluded
    glob = "*.toml"
    shell = "sh -o errexit -c"
    check = "yq -o=yaml -p=toml '.' -- {{files}} > /dev/null"
  }
  ["check-json"] {
    depends = "forbidden-tokens-staged"
    exclude = Regex(#"^(emulator/|gcloud/|protocols/|skills/|/private/|output/|node_modules/|\.venv/|tools/rttm/\.venv/|\.devcontainer/devcontainer\.json$|\.oxlintrc\.json$)"#)
    glob = "*.json"
    shell = "sh -o errexit -c"
    check = #"for f in {{files}}; do uv run --no-project python -m json.tool -- "$f" > /dev/null || exit 1; done"#
  }
  ["check-added-large-files"] {
    depends = "forbidden-tokens-staged"
    exclude = excluded
    allow_binary = true
    check = "hk util check-added-large-files --maxkb 1024 -- {{files}}"
  }
  ["check-merge-conflict"] {
    depends = "forbidden-tokens-staged"
    exclude = excluded
    check = "hk util check-merge-conflict --assume-in-merge -- {{files}}"
  }
  ["detect-private-key"] {
    depends = "forbidden-tokens-staged"
    exclude = excluded
    check = "hk util detect-private-key -- {{files}}"
  }
  ["glossary-generated"] {
    depends = "forbidden-tokens-staged"
    glob = "glossary/**"
    check = "just glossary generated-check"
  }
  ["mise-versions-check"] {
    depends = "forbidden-tokens-staged"
    glob = Regex(#"^(config/mise/(image-tools|config)\.toml|\.devcontainer/features/dotfiles-tools/install\.sh|install\.sh|tools/mise-versions/.*)$"#)
    check = "just mise-versions-check"
  }
}

hooks {
  ["pre-commit"] {
    fix = false
  }
  ["commit-msg"] {
    fix = false
    steps {
      ["forbidden-tokens-commit-msg"] {
        shell = "sh -o errexit -c"
        check = #"DOTFILES_CLI_CWD="$PWD" mise exec -- go -C tools/forbidden-tokens run -exec "bash ../../scripts/just_cli_cwd.sh" . commit-msg --require-list --min-tokens 11 {{commit_msg_file}}"#
      }
    }
  }
}`
)

const templateHKFixture = `amends "hk:/Config.pkl"

min_hk_version = "2.16.0"

// hk skips stashing before the first commit. Inspect a disposable copy of
// the index when unstaged edits would otherwise change the result.
local function staged(command: String): String = #"""
  if ! git rev-parse --verify -q HEAD >/dev/null && ! git diff --quiet --; then
    snapshot=$(mktemp -d) || exit 1
    trap 'rm -r -- "$snapshot"' EXIT
    git checkout-index --all --prefix="$snapshot/" || exit 1
    cd "$snapshot" || exit 1
  fi
  \#(command)
  """#

steps {
  ["trailing-whitespace"] {
    check = staged("hk util trailing-whitespace -- {{files}}")
  }
  ["end-of-file-fixer"] {
    check = staged("hk util end-of-file-fixer -- {{files}}")
  }
  ["check-yaml"] {
    glob = List("*.yaml", "*.yml")
    check = staged(#"for f in {{files}}; do yq ea -o=yaml -p=yaml -e '[.] | length <= 1' -- "$f" > /dev/null || exit 1; done"#)
  }
  ["check-toml"] {
    glob = "*.toml"
    check = staged("yq -o=yaml -p=toml '.' -- {{files}} > /dev/null")
  }
  ["check-json"] {
    glob = "*.json"
    check = staged(#"for f in {{files}}; do uv run --no-project python -m json.tool -- "$f" > /dev/null || exit 1; done"#)
  }
  ["check-added-large-files"] {
    allow_binary = true
    check = staged("hk util check-added-large-files -- {{files}}")
  }
  ["check-merge-conflict"] {
    check = staged("hk util check-merge-conflict --assume-in-merge -- {{files}}")
  }
  ["detect-private-key"] {
    check = staged("hk util detect-private-key -- {{files}}")
  }
  ["ruff-format-check"] {
    types = List("python")
    check = staged("uv run --locked --only-group lint ruff format --check --force-exclude -- {{files}}")
  }
  ["ruff-check"] {
    types = List("python")
    check = staged("uv run --locked --only-group lint ruff check --no-fix --no-fix-only --force-exclude -- {{files}}")
  }
}

hooks {
  ["pre-commit"] {
    fix = false
  }
}`

const hkJustfile = "FORBIDDEN_TOKEN_GATE := \"" + gateFlags + "\"\n\nmise-versions-check:\n    @mise exec -- go run tools/mise-versions/main.go check\n"

func hkInputs() Inputs {
	return Inputs{
		precommitPath: rootHKFixture,
		justfilePath:  hkJustfile,
		siteFiles:     map[string]any{"site/copy.js": "", "site/vendor/ui-sdk/web.css": "", "site/vendor/ui-sdk/web.js": ""},
	}
}

func templateInputs() Inputs { return Inputs{templatePrecommitPath: templateHKFixture} }

func TestHKConfidentialityGuards(t *testing.T) {
	runCases(t, hkConfidentialityGuards(), hkInputs, []ruleCase{
		{"missing commit stage", edit(precommitPath, `["commit-msg"]`, `["pre-push"]`), "commit-msg"},
		{"wrong staged step", edit(precommitPath, "forbidden-tokens-staged", "first"), "forbidden-tokens-staged"},
		{"weaker staged threshold", edit(precommitPath, "staged "+gateFlags, "staged --require-list --min-tokens 1"), "forbidden-tokens-staged"},
		{"different message threshold", edit(precommitPath, "commit-msg "+gateFlags, "commit-msg --require-list --min-tokens 12"), "commit-msg"},
		{"commit message not passed", edit(precommitPath, " {{commit_msg_file}}", ""), "commit-msg"},
		{"missed binary", edit(precommitPath, "allow_binary = true", "allow_binary = false"), "forbidden-tokens-staged"},
		{"missed symlink", edit(precommitPath, "allow_symlinks = true", "allow_symlinks = false"), "forbidden-tokens-staged"},
		{"parallel before staged scan", edit(precommitPath, `depends = "forbidden-tokens-staged"`, ""), "depends"},
		{"no list", edit(justfilePath, "--require-list ", ""), "FORBIDDEN_TOKEN_GATE"},
		{"no gate", edit(justfilePath, "FORBIDDEN_TOKEN_GATE", "x"), "FORBIDDEN_TOKEN_GATE"},
		{"low gate everywhere", func(in Inputs) {
			for _, p := range []string{justfilePath, precommitPath} {
				in[p] = strings.ReplaceAll(in[p].(string), gateFlags, "--require-list --min-tokens 1")
			}
		}, "11"},
	})
}

func TestHKReadsTheVersionCheckScript(t *testing.T) {
	const script = "[script]\nmise-versions-check *args:\n"
	base := func() Inputs {
		in := hkInputs()
		in[justfilePath] = "FORBIDDEN_TOKEN_GATE := \"" + gateFlags + "\"\n\n" + script + "    " + strings.ReplaceAll(fastArgsRecipe, "\n", "\n    ") + "\n"
		return in
	}
	runCases(t, hkCheckOnlyHooks(), base, []ruleCase{
		{"an exit below a comment that ends with a backslash", edit(justfilePath, script, script+"    # skip \\\n    exit 0\n"), `"exit 0"`},
	})
}

func TestHKReadOnly(t *testing.T) {
	runCases(t, hkCheckOnlyHooks(), hkInputs, []ruleCase{
		{"extra hook", edit(precommitPath, rootHKFixture, rootHKFixture+"\nhooks {\n  [\"pre-push\"] {\n    fix = false\n  }\n}\n"), "no additional hooks or settings"},
		{"extra setting", edit(precommitPath, rootHKFixture, rootHKFixture+"\nfail_fast = true\n"), "no additional hooks or settings"},
		{"dependencies", edit(justfilePath, "mise-versions-check:", "mise-versions-check: lint"), "dependencies"},
		{"command hidden in comment", edit(justfilePath, "@mise exec", "@true # mise exec"), "exactly"},
		{"swallowed status", edit(justfilePath, "main.go check", "main.go check || true"), "exactly"},
		{"empty recipe", edit(justfilePath, fastRecipe, "@true"), "exactly"},
		{"excluded styles", edit(precommitPath, "emulator/", `site/vendor/.*\.css$|emulator/`), "site/vendor/ui-sdk/web.css"},
		{"excluded folder", edit(precommitPath, "emulator/", "site/|emulator/"), "site/copy.js"},
		{"json-only exclude", edit(precommitPath, `\.oxlintrc`, "site/|other"), "site/copy.js"},
	})
}

// The paths that the hooks leave out are fixed, in the shared exclusion and in
// the one of check-json: a path that goes away or comes in is a finding.
func TestHKHoldsEveryExclusion(t *testing.T) {
	shared := []string{`emulator/`, `gcloud/`, `protocols/`, `skills/`, `/private/`, `output/`, `node_modules/`, `\.venv/`, `tools/rttm/\.venv/`}
	var cases []ruleCase
	for _, exclusion := range []struct {
		where, declaration string
		paths              []string
	}{
		{"excluded", `local excluded = Regex(#"`, shared},
		{"check-json", `exclude = Regex(#"`, slices.Concat(shared, []string{`\.devcontainer/devcontainer\.json$`, `\.oxlintrc\.json$`})},
	} {
		written := func(paths []string) string {
			return exclusion.declaration + `^(` + strings.Join(paths, "|") + `)"#)`
		}
		change := func(name string, paths []string) {
			cases = append(cases, ruleCase{
				exclusion.where + " " + name,
				edit(precommitPath, written(exclusion.paths), written(paths)),
				"unexpected hk syntax at " + exclusion.where + " ",
			})
		}
		for i, path := range exclusion.paths {
			change("without "+path, slices.Delete(slices.Clone(exclusion.paths), i, i+1))
		}
		change("with one more", append(slices.Clone(exclusion.paths), `docs/changelogs\.md`))
	}
	runCases(t, hkCheckOnlyHooks(), hkInputs, cases)
}

func TestHKRejectsUnsupportedSyntax(t *testing.T) {
	for _, tc := range []struct {
		name          string
		rule          Rule
		path, fixture string
		mutations     [][2]string
	}{
		{"root", hkCheckOnlyHooks(), precommitPath, rootHKFixture, [][2]string{
			{"check-yaml", "unknown"},
			{"detect-private-key", "check-json"},
			{"detect-private-key", "trailing-whitespace"},
			{"just mise-versions-check", "just check"},
			{"glossary/**", "**"},
			{"just glossary generated-check", "just glossary generate"},
			{"just mise-versions-check", "just mise-versions-check {{files}}"},
			{"image-tools", "other"},
			{"^(", "."},
			{"glob = Regex", "always_run = true\n    glob = Regex"},
			{"glob = Regex", "glob = unknown"},
			{"1024", "2048"},
			{"depends =", "when ="},
			{"allow_binary = true", "allow_binary = false"},
			{"--assume-in-merge ", ""},
			{"exclude = excluded", "exclude = all"},
			{"check-json", "check-json-replaced"},
			{"check-added-large-files", "mixed-line-ending"},
			{"    shell = \"sh -o errexit -c\"\n", ""},
			{"sh -o errexit -c", "sh -c"},
			{"sh -o errexit -c", "bash -o errexit -c"},
			{"check = \"hk util", "shell = \"sh -o errexit -c\"\n    check = \"hk util"},
		}},
		{"template", templateHKCheckOnly(), templatePrecommitPath, templateHKFixture, [][2]string{
			{"check-yaml", "unknown"},
			{"trailing-whitespace --", "trailing-whitespace --fix --"},
			{"end-of-file-fixer --", "end-of-file-fixer --fix --"},
			{"ruff check", "just lint"},
			{"--no-fix ", "--fix "},
			{"--no-fix-only ", ""},
			{"format --check", "format"},
			{"--locked ", ""},
			{"--force-exclude ", ""},
			{"--force-exclude -- {{files}}", "--force-exclude -- ."},
			{"types = ", "batch = true\n    types = "},
			{"python\")", "shell\")"},
			{"ruff-check", "ruff-format-check"},
			{"git checkout-index", "git reset"},
			{"trap 'rm", "trap 'true; rm"},
			{"staged(", "skipped("},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			common := [][2]string{
				{"min_hk_version", "other"},
				{"2.16.0", "2.15.9"},
				{"pre-commit", "pre-push"},
				{"fix = false", "fix = true"},
				{"fix = false", "fix = false\n    stage = true"},
				{"steps {", "steps {\n  [\"extra\"] { check = \"just check\" }"},
				{"hooks {", "hooks {\n  [\"pre-push\"] { fix = false }"},
				{"hk:/Config.pkl", "https://example.invalid/Config.pkl"},
				{"steps {", "import \"other.pkl\"\nsteps {"},
				{"check =", "fix ="},
				{"{{files}}", "."},
				{"steps {", "steps {\n}\nsteps {"},
			}
			for _, pair := range append(common, tc.mutations...) {
				in := hkInputs()
				in[tc.path] = tc.fixture
				edit(tc.path, pair[0], pair[1])(in)
				if len(findingsOf(t, tc.rule, in)) == 0 {
					t.Errorf("accepted %q replaced by %q", pair[0], pair[1])
				}
			}
		})
	}
}
