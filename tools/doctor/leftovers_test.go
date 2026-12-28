package main

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

// rig is a machine in memory, with a prune that writes to out.
type rig struct {
	pruner
	files    *fake.Files
	commands *fake.Commands
	terminal *fake.Terminal
	registry *fake.PersistedEnv
	hooks    *fake.Hooks
	out      *strings.Builder
}

func newRig(contents map[string]string) *rig {
	r := &rig{
		files:    fake.NewFiles(contents),
		commands: fake.NewCommands(),
		terminal: &fake.Terminal{},
		registry: fake.NewPersistedEnv(),
		hooks:    fake.NewHooks(),
		out:      &strings.Builder{},
	}
	r.pruner = pruner{
		doctor: &doctor{
			commands: r.commands, files: r.files, persisted: r.registry, hooks: r.hooks, home: "/home/x",
			host: machine.Host{OS: machine.Linux},
		},
		removal: r.files, terminal: r.terminal, out: r.out,
	}
	return r
}

func (r *rig) has(t *testing.T, name string, want bool) {
	t.Helper()
	if r.exists(name) != want {
		t.Errorf("%s is there = %v, want %v\n%s", name, !want, want, r.out)
	}
}

const nodes = "/m/installs/node/"

// roguesOnBothSystems has codex as npm puts it on Windows, claude as on Unix,
// and packages that must stay.
func roguesOnBothSystems() *rig {
	r := newRig(map[string]string{
		nodes + "24.15.0/node_modules/@openai/codex/package.json":    "{}",
		nodes + "24.15.0/node_modules/@openai/.codex-Ab12/codex.exe": "",
		nodes + "24.15.0/codex":                                                  "",
		nodes + "24.15.0/codex.cmd":                                              "",
		nodes + "24.15.0/codex.ps1":                                              "",
		nodes + "24.15.0/node_modules/leftpad/package.json":                      "{}",
		nodes + "22.9.0/lib/node_modules/@anthropic-ai/claude-code/package.json": "{}",
		nodes + "22.9.0/lib/node_modules/@anthropic-ai/other/package.json":       "{}",
		nodes + "22.9.0/bin/claude":                                              "",
		nodes + "22.9.0/bin/node":                                                "",
	})
	r.commands.Install("mise", fake.Reply{Stdout: "/m/installs/node/24.15.0\n"})
	return r
}

func TestANpmCopyIsFoundInBothLayouts(t *testing.T) {
	t.Parallel()
	got := roguesOnBothSystems().npmRogue().Sweep()
	want := []string{"22.9.0:@anthropic-ai/claude-code:claude", "24.15.0:@openai/codex:codex"}
	if !slices.Equal(got.Findings, want) || got.Unanswered != nil {
		t.Errorf("sweep = %+v, want %q", got, want)
	}
}

func TestACopyCountsOnceWhateverNamesItsNodeVersionHas(t *testing.T) {
	t.Parallel()
	r := roguesOnBothSystems()
	for _, alias := range []string{"24", "24.15", "latest"} {
		r.files.Link(nodes+alias, nodes+"24.15.0")
		r.has(t, nodes+alias+"/node_modules/@openai/codex/package.json", true)
	}
	want := []string{"22.9.0:@anthropic-ai/claude-code:claude", "24.15.0:@openai/codex:codex"}
	if got := r.npmRogue().Sweep(); !slices.Equal(got.Findings, want) || got.Unanswered != nil {
		t.Errorf("sweep = %+v, want %q", got, want)
	}
	if exit := r.npmGlobals(); exit != 0 || !strings.HasSuffix(r.out.String(), "2 removed, 0 still there\n") {
		t.Errorf("prune = %d, %q", exit, r.out)
	}
	r.has(t, nodes+"latest/node_modules/@openai/codex", false)
}

func TestANodeVersionInACircleOfLinksIsNotLost(t *testing.T) {
	t.Parallel()
	r := roguesOnBothSystems()
	r.files.Link(nodes+"24", nodes+"latest")
	r.files.Link(nodes+"latest", nodes+"24")
	versions := []string{"22.9.0", "24", "24.15.0", "latest"}
	if got, err := r.nodeVersions(nodes); err != nil || !slices.Equal(got, versions) {
		t.Errorf("nodeVersions() = %q, %v; want %q", got, err, versions)
	}
	copies := []string{"22.9.0:@anthropic-ai/claude-code:claude", "24.15.0:@openai/codex:codex"}
	if got := r.npmRogue().Sweep(); !slices.Equal(got.Findings, copies) || got.Unanswered != nil {
		t.Errorf("sweep = %+v, want %q", got, copies)
	}
}

func TestANodeFolderThatCannotBeFoundIsNotACleanMachine(t *testing.T) {
	t.Parallel()
	cases := map[string]fake.Reply{
		"mise fails":              {Stderr: "no node", ExitCode: 1},
		"mise says something":     {Stdout: "/usr/local\n"},
		"the folder is not there": {Stdout: "/gone/installs/node/24\n"},
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := roguesOnBothSystems()
			r.commands.Install("mise", reply)
			if sweep := r.npmRogue().Sweep(); len(sweep.Unanswered) != 1 || sweep.Findings != nil {
				t.Errorf("sweep = %+v, want only the reason", sweep)
			}
			if exit := r.npmGlobals(); exit != 1 || !strings.Contains(r.out.String(), "nothing was removed") {
				t.Errorf("prune = %d, %q; want a refusal", exit, r.out)
			}
			r.has(t, nodes+"24.15.0/codex", true)
		})
	}
	if sweep := newRig(nil).npmRogue().Sweep(); sweep.Findings != nil || sweep.Unanswered != nil {
		t.Errorf("without mise: sweep = %+v, want nothing", sweep)
	}
}

func TestAPruneRemovesTheNpmCopiesAndNothingElse(t *testing.T) {
	t.Parallel()
	r := roguesOnBothSystems()
	if exit := r.npmGlobals(); exit != 0 {
		t.Errorf("exit = %d, want 0\n%s", exit, r.out)
	}
	for _, gone := range []string{
		"24.15.0/node_modules/@openai", "24.15.0/codex", "24.15.0/codex.cmd", "24.15.0/codex.ps1",
		"22.9.0/lib/node_modules/@anthropic-ai/claude-code", "22.9.0/bin/claude",
	} {
		r.has(t, nodes+gone, false)
	}
	for _, kept := range []string{
		"24.15.0/node_modules/leftpad", "22.9.0/lib/node_modules/@anthropic-ai/other", "22.9.0/bin/node",
	} {
		r.has(t, nodes+kept, true)
	}
	reshim := func() int {
		count := 0
		for _, call := range r.commands.Calls() {
			if slices.Equal(call.Args, []string{"reshim"}) {
				count++
			}
		}
		return count
	}
	if reshim() != 1 || !strings.Contains(r.out.String(), "2 removed, 0 still there") {
		t.Errorf("reshims = %d, output = %q", reshim(), r.out)
	}
	// The second run has nothing to do.
	if exit := r.npmGlobals(); exit != 0 || reshim() != 1 || !strings.HasSuffix(r.out.String(), "0 removed, 0 still there\n") {
		t.Errorf("second prune = %d with %d reshims: %q", exit, reshim(), r.out)
	}
}

func TestACopyInUseIsNamedAndTheNextOneIsStillRemoved(t *testing.T) {
	t.Parallel()
	for _, open := range []string{"22.9.0/lib/node_modules/@anthropic-ai/claude-code/package.json", "22.9.0/bin/claude"} {
		r := roguesOnBothSystems()
		r.files.Use(nodes + open)
		if exit := r.npmGlobals(); exit != 1 {
			t.Errorf("exit = %d, want 1: a copy is still there", exit)
		}
		r.has(t, nodes+"24.15.0/node_modules/@openai/codex", false)
		if text := r.out.String(); !strings.Contains(text, "could NOT remove @anthropic-ai/claude-code from node 22.9.0") ||
			!strings.Contains(text, "1 removed, 1 still there") {
			t.Errorf("output = %q", text)
		}
	}
	// What npm left of an earlier cleanup shadows nothing.
	r := roguesOnBothSystems()
	r.files.Use(nodes + "24.15.0/node_modules/@openai/.codex-Ab12/codex.exe")
	if exit := r.npmGlobals(); exit != 0 {
		t.Errorf("exit = %d, want 0\n%s", exit, r.out)
	}
}

func TestAReshimThatFailedIsLeftToThePerson(t *testing.T) {
	t.Parallel()
	r := roguesOnBothSystems()
	r.commands.Install("mise", fake.Reply{Stdout: "/m/installs/node/24.15.0\n", Stderr: "locked", ExitCode: 0})
	r.commands.Answer("mise", []string{"reshim"}, fake.Reply{Stderr: "locked", ExitCode: 3})
	if exit := r.npmGlobals(); exit != 0 || !strings.Contains(r.out.String(), "run `mise reshim` by hand: exit 3: locked") {
		t.Errorf("prune = %d, %q", exit, r.out)
	}
}

// oldMac has every retired copy, and some that must stay.
func oldMac() *rig {
	r := newRig(map[string]string{
		"/p/lib/node_modules/pyright/index.js":      "",
		"/p/lib/node_modules/pyright/langserver.js": "",
		"/p/lib/node_modules/leftpad/package.json":  "",
		"/x/uv/tools/mypy/bin/mypy":                 "",
		"/x/uv/tools/marimo/bin/marimo":             "",
	})
	r.files.Link("/fake/bin/pyright", "/p/lib/node_modules/pyright/index.js")
	r.files.Link("/fake/bin/pyright-langserver", "/p/lib/node_modules/pyright/langserver.js")
	r.files.Link("/fake/bin/mypy", "/x/uv/tools/mypy/bin/mypy")
	for _, name := range []string{"pyright", "pyright-langserver", "mypy"} {
		r.commands.Install(name, fake.Reply{})
	}
	r.commands.Install("uv", fake.Reply{Stdout: "/x/uv/tools\r\n"})
	r.commands.Install("brew", fake.Reply{Stdout: "jq\nruff\n"})
	r.commands.Install("mise", fake.Reply{Stdout: `{"ruff":[{"version":"0.12.7","installed":true}]}`})
	r.terminal.Do = func(command []string) int {
		if slices.Equal(command, []string{"uv", "tool", "uninstall", "mypy"}) {
			_ = r.files.Remove("/x/uv/tools/mypy")
		}
		return 0
	}
	return r
}

func TestEveryToolIsAskedForWhatItBrought(t *testing.T) {
	t.Parallel()
	r := oldMac()
	want := []string{
		"uv-tool:mypy", "brew:ruff", "mise-unmanaged:ruff@0.12.7", "path:mypy:/fake/bin/mypy",
		"path:pyright:/fake/bin/pyright", "path:pyright-langserver:/fake/bin/pyright-langserver",
	}
	if got := r.pythonRetired().Sweep(); !slices.Equal(got.Findings, want) || got.Unanswered != nil {
		t.Errorf("sweep = %+v\nwant %q", got, want)
	}
	r.commands.Install("brew", fake.Reply{Stdout: "ruff\n", Stderr: "locked", ExitCode: 1})
	if got := r.pythonRetired().Sweep(); !slices.Equal(got.Unanswered, []string{"brew: exit 1: locked"}) {
		t.Errorf("unanswered = %q", got.Unanswered)
	}
}

func TestAPruneTakesTheRetiredToolsAwayWithWhatBroughtThem(t *testing.T) {
	t.Parallel()
	r := oldMac()
	if exit := r.pythonTools(); exit != 0 {
		t.Errorf("exit = %d, want 0\n%s", exit, r.out)
	}
	want := [][]string{{"uv", "tool", "uninstall", "mypy"}, {"brew", "uninstall", "ruff"}, {"mise", "uninstall", "ruff@0.12.7"}}
	if !slices.EqualFunc(r.terminal.Commands, want, slices.Equal) {
		t.Errorf("commands = %q, want %q", r.terminal.Commands, want)
	}
	r.has(t, "/p/lib/node_modules/pyright", false)
	r.has(t, "/p/lib/node_modules/leftpad", true)
	r.has(t, "/x/uv/tools/marimo", true)
	for _, line := range []string{
		"gone path:mypy:/fake/bin/mypy\n",
		"removed path:pyright-langserver:/fake/bin/pyright-langserver\n",
	} {
		if !strings.Contains(r.out.String(), line) {
			t.Errorf("output = %q, want %q in it", r.out, line)
		}
	}
}

func TestThePyrightOfAProjectStays(t *testing.T) {
	t.Parallel()
	r := newRig(map[string]string{"/proj/node_modules/pyright/index.js": ""})
	r.files.Link("/fake/bin/pyright", "/proj/node_modules/pyright/index.js")
	r.commands.Install("pyright", fake.Reply{})
	r.commands.Install("uv", fake.Reply{Stdout: "/x/uv/tools\n"})
	if exit := r.pythonTools(); exit != 0 || !strings.Contains(r.out.String(), "left path:pyright:/fake/bin/pyright (nothing here knows") {
		t.Errorf("prune = %d, %q", exit, r.out)
	}
	r.has(t, "/proj/node_modules/pyright/index.js", true)
}

func TestAFailedUninstallFailsTheRunAfterTheRestWasTried(t *testing.T) {
	t.Parallel()
	r := oldMac()
	r.terminal.Do = func(command []string) int { return map[string]int{"uv": 2}[command[0]] }
	if exit := r.pythonTools(); exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	if text := r.out.String(); !strings.Contains(text, "could NOT remove uv-tool:mypy: exit 2") || !strings.Contains(text, "removed brew:ruff") {
		t.Errorf("output = %q", text)
	}
	broken := oldMac()
	broken.terminal.StartErr = errors.New("cannot start")
	if exit := broken.pythonTools(); exit != 1 || !strings.Contains(broken.out.String(), "cannot start") {
		t.Errorf("prune = %d, %q", exit, broken.out)
	}
}

func TestAToolThatDidNotAnswerFailsThePruneToo(t *testing.T) {
	t.Parallel()
	r := newRig(nil)
	r.commands.Install("mise", fake.Reply{Stderr: "bad config", ExitCode: 1})
	if exit := r.pythonTools(); exit != 1 || !strings.Contains(r.out.String(), "not looked at: mise: exit 1: bad config") {
		t.Errorf("prune = %d, %q", exit, r.out)
	}
	noUv := newRig(nil)
	if exit := noUv.pythonTools(); exit != 1 || !strings.Contains(noUv.out.String(), "not looked at: uv: it is not on PATH") {
		t.Errorf("prune without uv = %d, %q", exit, noUv.out)
	}
	clean := newRig(nil)
	clean.commands.Install("uv", fake.Reply{Stdout: "/x/uv/tools\n"})
	if exit := clean.pythonTools(); exit != 0 || clean.out.String() != "no retired Python tool was found\n" {
		t.Errorf("prune = %d, %q", exit, clean.out)
	}
}
