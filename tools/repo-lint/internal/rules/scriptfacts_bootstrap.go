package rules

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
)

// bootstrapPs1 is the Windows one-liner that connects a bare machine to the
// just chain (ADR 0039).
const bootstrapPs1 = "bootstrap.ps1"

// bootstrapFacts: keep the one-liner safe to decode in Windows PowerShell
// 5.1 before checking the script's structure. "Code" excludes comment lines.
func bootstrapFacts() Rule {
	bootstrapFactList := []scriptFact{
		fact("test_runs_full_chain_in_order", chainInOrder),
		fact("test_clones_over_https_never_ssh",
			has(bootstrapPs1, "https://github.com/hironow/dotfiles"),
			onBootstrapCode(lacks(bootstrapPs1, "git@github.com"))),
		fact("test_no_submodule_update", onBootstrapCode(lacksFold(bootstrapPs1, "submodule"))),
		fact("test_invokes_git_bash_as_login_shell", matches(bootstrapPs1, `bash\.exe`), has(bootstrapPs1, "-lc")),
		fact("test_resolves_git_bash_via_scoop_prefix", has(bootstrapPs1, "scoop prefix git")),
		fact("test_gates_on_minimum_just_version", has(bootstrapPs1, "scoop update just"), onBootstrapCode(matches(bootstrapPs1, `-notmatch '.*minimum-version`))),
		fact("test_base_tool_set_membership", baseToolSet, onBootstrapCode(has(bootstrapPs1, "scoop install"))),
		fact("test_installs_only_missing_tools", onBootstrapCode(matches(bootstrapPs1, `Get-Command\s+\$_`))),
		fact("test_handles_execution_policy", has(bootstrapPs1, "ExecutionPolicy")),
		fact("test_refreshes_path_after_scoop",
			matches(bootstrapPs1, `GetEnvironmentVariable\(\s*['"]Path['"]`, `\$env:Path\s*=\s*"\$env:Path;`),
			has(bootstrapPs1, "ExpandEnvironmentVariables")),
		fact("test_scoop_mutations_run_out_of_process", scoopMutationsOutOfProcess),
		fact("test_scoop_prefix_trusts_exit_code", onBootstrapCode(matches(bootstrapPs1, `scoop prefix git[\s\S]{0,200}LASTEXITCODE`))),
		fact("test_guards_existing_clone_identity", matches(bootstrapPs1, `remote\s+get-url\s+origin`)),
		fact("test_reads_dotfiles_host_env", has(bootstrapPs1, "DOTFILES_HOST")),
		fact("test_winget_exit_codes_are_answers_not_errors", wingetThroughInvokeWinget),
		fact("test_never_invokes_forbidden_package_managers",
			noMatch(bootstrapPs1, `\bnpm\b`, `\byarn\b`, `\bpnpm\b`, `\bcorepack\b`)),
	}
	const id = "bootstrap-facts"
	rule := factRule(
		id,
		"the Windows bootstrap clones over HTTPS, deploys only hironow/dotfiles, runs the just chain in order through a login Git Bash, and isolates scoop and winget",
		[]string{bootstrapPs1},
		bootstrapFactList,
	)
	check := rule.check
	rule.check = func(in Inputs) []Finding {
		text, _ := in[bootstrapPs1].(string)
		for i := range len(text) {
			if text[i] > 127 {
				return []Finding{{Path: bootstrapPs1, Rule: id, Message: "must be ASCII-only for Windows PowerShell 5.1"}}
			}
		}
		return check(in)
	}
	return rule
}

// onBootstrapCode runs checks over the test's _code(): the lines of
// text.splitlines() that do not start with "#" after lstrip(), joined by "\n".
func onBootstrapCode(checks ...factCheck) factCheck {
	return func(files map[string]string) []string {
		code := maps.Clone(files)
		code[bootstrapPs1] = strings.Join(pyCodeLines(files[bootstrapPs1]), "\n")
		var out []string
		for _, c := range checks {
			for _, problem := range c(code) {
				out = append(out, problem+" (outside a comment)")
			}
		}
		return out
	}
}

// chainInOrder: each recipe runs through Invoke-Just, in dependency order.
func chainInOrder(files map[string]string) []string {
	// bootstrapChain is the just chain, in the order bootstrap runs it.
	bootstrapChain := []string{"add-scoop", "deploy", "harden-env", "sync-agents", "restore-skills-lock", "doctor"}

	text := files[bootstrapPs1]
	var out []string
	var positions []int
	for _, recipe := range bootstrapChain {
		loc := invokeJust(recipe).Find(text)
		if loc == nil {
			out = append(out, fmt.Sprintf("%s must run 'just %s' via Invoke-Just", bootstrapPs1, recipe))
			continue
		}
		positions = append(positions, loc[0])
	}
	if len(out) == 0 && !slices.IsSorted(positions) {
		out = append(out, "the chain must run in order: "+strings.Join(bootstrapChain, " -> "))
	}
	return out
}

// invokeJust finds the recipe's Invoke-Just call.
func invokeJust(recipe string) pyPattern {
	return pyCompile(`Invoke-Just\s+["']` + regexp.QuoteMeta(recipe) + `\b`)
}

func newBaseToolsDecl() *regexp.Regexp { return pyRegexp(`\$baseTools\s*=\s*@\(([^)]*)\)`) }

// baseToolSet: the base set covers the chain floor, mise and pwsh.
func baseToolSet(files map[string]string) []string {
	baseToolsDecl := newBaseToolsDecl()

	quotedWord := regexp.MustCompile(`'([^']+)'`)

	m := baseToolsDecl.FindStringSubmatch(strings.Join(pyCodeLines(files[bootstrapPs1]), "\n"))
	if m == nil {
		return []string{bootstrapPs1 + " must declare its base tool set as $baseTools = @(...)"}
	}
	tools := map[string]bool{}
	for _, q := range quotedWord.FindAllStringSubmatch(m[1], -1) {
		tools[q[1]] = true
	}
	var out []string
	for _, want := range []string{"git", "just", "jq", "mise", "pwsh"} {
		if !tools[want] {
			out = append(out, "the base tool set must hold "+want)
		}
	}
	return out
}

// scoopMutationsOutOfProcess: every code line that installs or updates with
// scoop runs it through cmd /c.
func scoopMutationsOutOfProcess(files map[string]string) []string {
	var out []string
	for _, line := range pyCodeLines(files[bootstrapPs1]) {
		for _, cmd := range []string{"scoop install", "scoop update"} {
			if strings.Contains(line, cmd) && !strings.Contains(line, "cmd /c") {
				out = append(out, fmt.Sprintf("'%s' must run via cmd /c: %s", cmd, strings.TrimSpace(line)))
			}
		}
	}
	return out
}

// (?ms)^function Invoke-Winget\b.*?^\}: an empty .*? leaves ^ no line
// start, so .*? takes the character after the name, and \b asks that it
// is not a word character.
func newInvokeWingetBody() *regexp.Regexp { return pyRegexp(`(?ms)^function Invoke-Winget\W.*?^\}`) }

func newWingetCall() pyPattern { return pyCompile(`(?m)^\s*winget\b`) }

// wingetThroughInvokeWinget: winget's exit codes are answers, so its one call
// sits in Invoke-Winget, which turns off the native-command error preference.
func wingetThroughInvokeWinget(files map[string]string) []string {
	invokeWingetBody := newInvokeWingetBody()

	wingetCall := newWingetCall()

	text := files[bootstrapPs1]
	body := invokeWingetBody.FindString(text)
	if body == "" {
		return []string{bootstrapPs1 + " must run winget through function Invoke-Winget"}
	}
	var out []string
	for _, s := range []string{"$PSNativeCommandUseErrorActionPreference = $false", "| Out-Host"} {
		if !strings.Contains(body, s) {
			out = append(out, fmt.Sprintf("Invoke-Winget must hold %q", s))
		}
	}
	if n := len(wingetCall.FindAll(text)); n != 1 {
		out = append(out, fmt.Sprintf("every winget call must go through Invoke-Winget: %d winget lines", n))
	}
	return out
}
