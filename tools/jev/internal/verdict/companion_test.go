package verdict_test

import (
	"reflect"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/verdict"
)

// The companion invocation is evidence, never a command to run. It is read
// only when it is simple enough to prove what the wrapper passed on, so these
// tests hold both halves: which invocations are read, and which are refused.

func TestCompanionArgumentsReadsASimpleInvocation(t *testing.T) {
	for _, one := range []struct {
		name    string
		command string
		want    map[string]string
	}{
		{
			"the plain form", `node /p/codex-companion.mjs task --model sol --effort high`,
			map[string]string{"model": "sol", "effort": "high"},
		},
		{
			"node by its Windows name", `node.exe /p/codex-companion.mjs task --model sol`,
			map[string]string{"model": "sol"},
		},
		{
			"node at the root", `/node /p/codex-companion.mjs task --model sol`,
			map[string]string{"model": "sol"},
		},
		{
			"node under a Windows path", `C:/tools/node.exe /p/codex-companion.mjs task --model sol`,
			map[string]string{"model": "sol"},
		},
		{
			"a backslash separator that survived quoting",
			`'C:\tools\node.exe' /p/codex-companion.mjs task --model sol`,
			map[string]string{"model": "sol"},
		},
		{"no flags at all", `node /p/codex-companion.mjs task`, map[string]string{}},
		{
			"an attached value", `node /p/codex-companion.mjs task --model=sol --effort=high`,
			map[string]string{"model": "sol", "effort": "high"},
		},
		{
			"the short model option", `node /p/codex-companion.mjs task -m sol`,
			map[string]string{"model": "sol"},
		},
		{
			"booleans take no value", `node /p/codex-companion.mjs task --write --json --model sol`,
			map[string]string{"model": "sol"},
		},
		{
			"a single-quoted value", `node /p/codex-companion.mjs task --model 'sol' --effort high`,
			map[string]string{"model": "sol", "effort": "high"},
		},
		{
			"a double-quoted value", `node "/p/codex-companion.mjs" task --model "sol"`,
			map[string]string{"model": "sol"},
		},
		{
			"an empty value", `node /p/codex-companion.mjs task --model "" --effort high`,
			map[string]string{"model": "", "effort": "high"},
		},
		{
			"an escaped space in a value", `node /p/codex-companion.mjs task --cwd /a\ b`,
			map[string]string{"cwd": `/a b`},
		},
		{
			"the task text after -- is not read for flags",
			`node /p/codex-companion.mjs task --model sol -- --effort high`,
			map[string]string{"model": "sol"},
		},
		{
			"a comment hides the rest of the line",
			`node /p/codex-companion.mjs task --model sol # --effort high`,
			map[string]string{"model": "sol"},
		},
	} {
		t.Run(one.name, func(t *testing.T) {
			values, ok := verdict.CompanionArguments(one.command)
			if !ok {
				t.Fatalf("the invocation was refused")
			}
			if !reflect.DeepEqual(values, one.want) {
				t.Fatalf("values = %v, want %v", values, one.want)
			}
		})
	}
}

func TestCompanionArgumentsRefusesWhatItCannotProve(t *testing.T) {
	for _, one := range []struct {
		name    string
		command string
	}{
		{"another program", `python /p/codex-companion.mjs task --model sol`},
		{"another script", `node /p/other.mjs task --model sol`},
		{"another subcommand", `node /p/codex-companion.mjs run --model sol`},
		{"nothing after the script", `node /p/codex-companion.mjs`},
		{"a second command", `node /p/codex-companion.mjs task --model sol; rm -rf /`},
		{"a trailing shell operator", `node /p/codex-companion.mjs task --model sol ;`},
		{"a pipe", `node /p/codex-companion.mjs task --model sol | tee log`},
		{"a substitution", "node /p/codex-companion.mjs task --model $(id)"},
		{"a backquote", "node /p/codex-companion.mjs task --model `id`"},
		{"two lines", "node /p/codex-companion.mjs task\nrm -rf /"},
		{"an unknown option", `node /p/codex-companion.mjs task --sudo`},
		{"a repeated flag", `node /p/codex-companion.mjs task --model sol --model luna`},
		{"a value with nothing after it", `node /p/codex-companion.mjs task --model`},
		{"the short option with an attached value", `node /p/codex-companion.mjs task -m=sol`},
		{"an unclosed single quote", `node /p/codex-companion.mjs task --model 'sol`},
		{"an unclosed double quote", `node /p/codex-companion.mjs task --model "sol`},
		{"a backslash at the very end", `node /p/codex-companion.mjs task --model sol\`},
		{"a backslash at the end inside quotes", `node /p/codex-companion.mjs task --model "sol\`},
	} {
		t.Run(one.name, func(t *testing.T) {
			if values, ok := verdict.CompanionArguments(one.command); ok {
				t.Fatalf("the invocation was read as %v", values)
			}
		})
	}
}

func TestCompanionChoiceNeedsBothTheModelAndTheEffort(t *testing.T) {
	model, level, ok := verdict.CompanionChoice(
		`node /p/codex-companion.mjs task --model gpt-6-astra --effort low`)
	if !ok || model != "gpt-6-astra" || level != "low" {
		t.Fatalf("choice = (%q, %q, %v)", model, level, ok)
	}
	for _, command := range []string{
		`node /p/codex-companion.mjs task --model gpt-6-astra`,
		`node /p/codex-companion.mjs task --effort low`,
		`node /p/codex-companion.mjs task`,
		`python /p/codex-companion.mjs task --model gpt-6-astra --effort low`,
	} {
		if model, level, ok := verdict.CompanionChoice(command); ok {
			t.Fatalf("%s: choice = (%q, %q), want none", command, model, level)
		}
	}
}
