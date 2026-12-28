package rules

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	templatePrecommitPath = "templates/agent-baseline/hk.pkl"
	siteFiles             = "site/**"
)

func recipeHeader(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(name) + `:(.*)$`)
}

// recipeCommands is the recipe's command lines as its shell reads them,
// trimmed, with the comments (from a # that starts a word, outside quotes) and
// blank lines dropped. just joins a line that ends with a backslash to the next
// one, in a comment too; a script reaches the shell as it is.
func recipeCommands(justfile, name string) []string {
	body, _ := recipeBody(justfile, name)
	lines := commandLines(body)
	if !isScript(justfile, name, body) {
		lines = strings.Split(regexp.MustCompile(`\\\n[ \t]*`).ReplaceAllString(body, ""), "\n")
	}
	var out []string
	for _, line := range lines {
		if line = strings.TrimSpace(dropShellComment(line)); line != "" {
			out = append(out, line)
		}
	}
	return out
}

// isScript reports whether just runs the recipe as one file: it has a shebang
// or a script attribute, alone, in a list or with an interpreter.
func isScript(justfile, name, body string) bool {
	attributes := regexp.MustCompile(`(?m)(?:^\[.*\n)+^` + regexp.QuoteMeta(name) + `:`).FindString(justfile)
	attributes = regexp.MustCompile(`'[^'\n]*'|"[^"\n]*"`).ReplaceAllString(attributes, "")
	return strings.HasPrefix(strings.TrimSpace(body), "#!") || regexp.MustCompile(`[\[,]\s*script\s*[\],(:]`).MatchString(attributes)
}

// dropShellComment cuts a line at a # that starts a word outside quotes.
func dropShellComment(line string) string {
	var quote rune
	wordStart := true
	for i, c := range line {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '#' && wordStart:
			return line[:i]
		}
		wordStart = quote == 0 && (c == ' ' || c == '\t')
	}
	return line
}

// fastRecipe is the whole body of the fast version check: one command whose
// failure fails the hook.
const fastArgsRecipe = `set -eu
case "${1:-}" in -h|--help) printf '%s\n' 'usage: just mise-versions-check [--root DIR] (read-only)'; exit 0 ;; esac
export DOTFILES_CLI_CWD={{ quote(invocation_directory()) }}
mise exec -- go run tools/mise-versions/main.go check "$@"`
const fastRecipe = "@mise exec -- go run tools/mise-versions/main.go check"

const (
	hkVersion      = "2.16.0"
	hkExcluded     = `^(emulator/|gcloud/|protocols/|skills/|/private/|output/|node_modules/|\.venv/|tools/rttm/\.venv/|docs/changelogs\.md)`
	hkJSONExcluded = `^(emulator/|gcloud/|protocols/|skills/|/private/|output/|node_modules/|\.venv/|tools/rttm/\.venv/|docs/changelogs\.md|\.devcontainer/devcontainer\.json$|\.oxlintrc\.json$)`
	hkVersionFiles = `^(config/mise/(image-tools|config)\.toml|\.devcontainer/features/dotfiles-tools/install\.sh|install\.sh|tools/mise-versions/.*)$`
	hkStaged       = `local function staged(command: String): String = #"""
  if ! git rev-parse --verify -q HEAD >/dev/null && ! git diff --quiet --; then
    snapshot=$(mktemp -d) || exit 1
    trap 'rm -r -- "$snapshot"' EXIT
    git checkout-index --all --prefix="$snapshot/" || exit 1
    cd "$snapshot" || exit 1
  fi
  \#(command)
  """#`
)

func hkGate(justfile string) (string, bool) {
	gates := regexp.MustCompile(`(?m)^FORBIDDEN_TOKEN_GATE := "--require-list --min-tokens ([0-9]+)"$`).FindAllStringSubmatch(justfile, -1)
	if len(gates) != 1 {
		return "", false
	}
	n, err := strconv.Atoi(gates[0][1])
	return "--require-list --min-tokens " + gates[0][1], err == nil && n >= 11
}

// hkScanCommand runs the scan from source, so the hook never trusts a built file.
// Paths in git's environment and in {{commit_msg_file}} are relative to $PWD.
const hkScanCommand = `DOTFILES_CLI_CWD="$PWD" mise exec -- go -C tools/forbidden-tokens run -exec "bash ../../scripts/just_cli_cwd.sh" . `

func hkStageGuard(gate string) string {
	return `steps {
  ["forbidden-tokens-staged"] {
    allow_binary = true
    allow_symlinks = true
    shell = "sh -o errexit -c"
    check = #"` + hkScanCommand + `staged ` + gate + `"#
  }`
}

func hkMessageGuard(gate string) string {
	return `  ["commit-msg"] {
    fix = false
    steps {
      ["forbidden-tokens-commit-msg"] {
        shell = "sh -o errexit -c"
        check = #"` + hkScanCommand + `commit-msg ` + gate + ` {{commit_msg_file}}"#
      }
    }
  }`
}

func hkConfidentialityGuards() Rule {
	const id = "hk-confidentiality-guards"
	return Rule{
		ID: id, Why: "the staged guard runs before the other checks, and both guards enforce the same token gate",
		Inputs: []Input{{Path: precommitPath, Format: Text}, {Path: justfilePath, Format: Text}},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: precommitPath}
			just, _ := in[justfilePath].(string)
			gate, ok := hkGate(just)
			if !ok {
				r.addAt(justfilePath, "FORBIDDEN_TOKEN_GATE must require a list of at least 11 tokens")
				return r.out
			}
			cfg, _ := in[precommitPath].(string)
			if !strings.Contains(cfg, hkStageGuard(gate)) {
				r.add("forbidden-tokens-staged must run first for all staged files with %s", gate)
			}
			if !strings.Contains(cfg, hkMessageGuard(gate)) {
				r.add("forbidden-tokens-commit-msg must check the commit-msg file with %s", gate)
			}
			for _, step := range hkChecks(false) {
				name := step.name
				if strings.Contains(cfg, `["`+name+`"]`) && !strings.Contains(cfg, `["`+name+"\"] {\n    depends = \"forbidden-tokens-staged\"\n") {
					r.add("%s needs depends = \"forbidden-tokens-staged\"", name)
				}
			}
			return r.out
		},
	}
}

// Accept only these declarations. Pkl can run code and import other modules,
// so the audit never evaluates a repository's configuration.
type hkStep struct{ name, filter, command string }

func hkChecks(template bool) []hkStep {
	limit := "--maxkb 1024 "
	if template {
		limit = ""
	}
	steps := []hkStep{
		{"check-yaml", `glob = List("*.yaml", "*.yml")`, `#"for f in {{files}}; do yq ea -o=yaml -p=yaml -e '[.] | length <= 1' -- "$f" > /dev/null || exit 1; done"#`},
		{"check-toml", `glob = "*.toml"`, `"yq -o=yaml -p=toml '.' -- {{files}} > /dev/null"`},
		{"check-json", `glob = "*.json"`, `#"for f in {{files}}; do uv run --no-project python -m json.tool -- "$f" > /dev/null || exit 1; done"#`},
		{"check-added-large-files", "allow_binary = true", `"hk util check-added-large-files ` + limit + `-- {{files}}"`},
		{"check-merge-conflict", "", `"hk util check-merge-conflict --assume-in-merge -- {{files}}"`},
		{"detect-private-key", "", `"hk util detect-private-key -- {{files}}"`},
	}
	if !template {
		return append(
			steps,
			hkStep{"glossary-generated", `glob = "glossary/**"`, `"just glossary generated-check"`},
			hkStep{"mise-versions-check", `glob = Regex(#"` + hkVersionFiles + `"#)`, `"just mise-versions-check"`},
		)
	}
	return slices.Concat(
		[]hkStep{
			{"trailing-whitespace", "", `"hk util trailing-whitespace -- {{files}}"`},
			{"end-of-file-fixer", "", `"hk util end-of-file-fixer -- {{files}}"`},
		}, steps, []hkStep{
			{"ruff-format-check", `types = List("python")`, `"uv run --locked --only-group lint ruff format --check --force-exclude -- {{files}}"`},
			{"ruff-check", `types = List("python")`, `"uv run --locked --only-group lint ruff check --no-fix --no-fix-only --force-exclude -- {{files}}"`},
		})
}

func (s hkStep) declaration(template bool) string {
	var b strings.Builder
	fmt.Fprintf(&b, "  [%q] {\n", s.name)
	if template {
		s.command = "staged(" + s.command + ")"
	} else {
		b.WriteString("    depends = \"forbidden-tokens-staged\"\n")
		switch s.name {
		case "check-json":
			b.WriteString(`    exclude = Regex(#"` + hkJSONExcluded + "\"#)\n")
		case "glossary-generated", "mise-versions-check":
		default:
			b.WriteString("    exclude = excluded\n")
		}
	}
	if s.filter != "" {
		fmt.Fprintf(&b, "    %s\n", s.filter)
	}
	if !template {
		switch s.name {
		case "check-yaml", "check-toml", "check-json":
			// On Windows hk runs a string command with cmd.exe, which cannot run
			// these POSIX commands. This is the shell hk uses everywhere else.
			b.WriteString("    shell = \"sh -o errexit -c\"\n")
		}
	}
	fmt.Fprintf(&b, "    check = %s\n  }\n", s.command)
	return b.String()
}

func checkHK(r *report, src, gate string, template bool) {
	rest := src
	consume := func(label, want string) bool {
		for strings.HasPrefix(rest, "//") || strings.HasPrefix(rest, "\n") {
			_, rest, _ = strings.Cut(rest, "\n")
		}
		after, ok := strings.CutPrefix(rest, want)
		if !ok {
			r.add("unexpected hk syntax at %s (line %d), expected the approved check-only declaration", label, 1+strings.Count(src[:len(src)-len(rest)], "\n"))
			return false
		}
		rest = after
		return true
	}
	if !consume("config", "amends \"hk:/Config.pkl\"\n") || !consume("min_hk_version", "min_hk_version = \""+hkVersion+"\"\n") {
		return
	}
	if template {
		if !consume("staged", hkStaged+"\n") || !consume("steps", "steps {\n") {
			return
		}
	} else if !consume("excluded", `local excluded = Regex(#"`+hkExcluded+"\"#)\n") || !consume("forbidden-tokens-staged", hkStageGuard(gate)+"\n") {
		return
	}
	for _, step := range hkChecks(template) {
		if !consume(step.name, step.declaration(template)) {
			return
		}
	}
	if !consume("steps", "}\n") || !consume("pre-commit", `hooks {
  ["pre-commit"] {
    fix = false
  }
`) {
		return
	}
	if !template && !consume("commit-msg", hkMessageGuard(gate)+"\n") {
		return
	}
	if strings.TrimSpace(rest) != "}" {
		r.add("hk supports no additional hooks or settings after the required stages")
	}
}

// Scan both the shared exclusion and explicit per-step exclusions. checkHK
// separately rejects any declaration outside the reviewed subset.
func hkExclusions(src string, check func(where, pattern string)) {
	step := ""
	for src != "" {
		var line string
		line, src, _ = strings.Cut(src, "\n")
		line = strings.TrimSpace(line)
		if name, ok := strings.CutPrefix(line, `["`); ok {
			step, _, _ = strings.Cut(name, `"]`)
			continue
		}
		raw, ok := strings.CutPrefix(line, `exclude = Regex(#"`)
		if !ok {
			raw, ok = strings.CutPrefix(line, `local excluded = Regex(#"`)
		}
		if !ok {
			continue
		}
		pattern, ok := strings.CutSuffix(raw, `"#)`)
		if !ok {
			tail, rest, closed := strings.Cut(src, `"#)`)
			if !closed {
				check("exclude "+step, "(")
				return
			}
			pattern = raw + "\n" + tail
			src = rest
		}
		check("exclude "+step, pattern)
	}
}

func hkCheckOnlyHooks() Rule {
	const id = "hk-check-only-hooks"
	return Rule{
		ID: id, Why: "the git hooks only check staged files, and the version and glossary checks run for their inputs alone",
		Inputs: []Input{{Path: precommitPath, Format: Text}, {Path: justfilePath, Format: Text}, {Path: siteFiles, Format: Text, Glob: true}},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: precommitPath}
			text, _ := in[justfilePath].(string)
			cfg, _ := in[precommitPath].(string)
			gate, _ := hkGate(text)
			checkHK(r, cfg, gate, false)
			name := "mise-versions-check"
			expected := []string{fastRecipe}
			if recipeHeader(name + " *args").MatchString(text) {
				name += " *args"
				expected = strings.Split(fastArgsRecipe, "\n")
			}
			if m := recipeHeader(name).FindStringSubmatch(text); m == nil {
				r.addAt(justfilePath, "the justfile has no mise-versions-check recipe")
			} else if strings.TrimSpace(m[1]) != "" {
				r.addAt(justfilePath, "mise-versions-check must have no dependencies; the hook stays fast")
			}
			if cmds := recipeCommands(text, name); !slices.Equal(cmds, expected) {
				r.addAt(justfilePath, "mise-versions-check must run exactly %q, not %q", expected, cmds)
			}

			files, _ := in[siteFiles].(map[string]any)
			hkExclusions(cfg, func(where, pattern string) {
				re, err := excludeRegexp(pattern)
				if err != nil {
					r.add("cannot read the %s as an RE2 regexp (%v)", where, err)
					return
				}
				for _, f := range slices.Sorted(maps.Keys(files)) {
					if re.MatchString(f) {
						r.add("the %s leaves %s out; the hooks must still read the vendored files", where, f)
					}
				}
			})
			return r.out
		},
	}
}

func templateHKCheckOnly() Rule {
	const id = "template-hk-check-only"
	return Rule{
		ID: id, Why: "the scaffold checks staged Python with Ruff and never fixes or runs at pre-push",
		Inputs: []Input{{Path: templatePrecommitPath, Format: Text}},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: templatePrecommitPath}
			cfg, _ := in[templatePrecommitPath].(string)
			checkHK(r, cfg, "", true)
			return r.out
		},
	}
}
