package main

import (
	"bytes"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

const warpEnabled = `{"installed":[{"pluginId":"warp@mk","enabled":true}]}`

// codexHost is a Windows host whose Codex answers as told and whose files are
// named below the home of Codex.
func codexHost(t *testing.T, variables map[string]string, codex fake.Reply, codexHome string, files map[string]string) (*doctor, *fake.Commands) {
	t.Helper()
	commands := fake.NewCommands()
	commands.Install("codex", codex)
	contents := map[string]string{}
	for name, text := range files {
		contents[filepath.Join(codexHome, filepath.FromSlash(name))] = text
	}
	return &doctor{
		commands: commands,
		files:    fake.NewFiles(contents),
		home:     "/home/x",
		host:     machine.Host{OS: machine.Windows},
		env:      func(name string) string { return variables[name] },
	}, commands
}

const scriptHook = `{"hooks":{"Stop":[{"hooks":[{"command":"./x.sh"}]}]}}`

func TestTheHooksOfEveryCachedVersionAreFoundInBothPlaces(t *testing.T) {
	t.Parallel()
	for _, name := range []string{
		"plugins/cache/mk/warp/1.0.0/hooks/hooks.json",
		"plugins/cache/mk/warp/1.0.0/hooks.json",
	} {
		d, commands := codexHost(t, nil, fake.Reply{Stdout: warpEnabled}, "/home/x/.codex", map[string]string{
			name:                       scriptHook,
			"plugins/cache/README.md":  "not a marketplace",
			"plugins/cache/mk/note":    "not a plugin",
			"plugins/cache/mk/warp/.x": "not a version",
		})
		findings := d.codexPluginHooks()
		if len(findings) != 1 || findings[0].Line.Level != report.Warn || !strings.Contains(findings[0].Line.Detail, "warp@mk") {
			t.Errorf("%s: findings = %v, want one WARN about warp@mk", name, findings)
		}
		if got := argsOf(t, commands, "codex"); !slices.Equal(got, []string{"plugin", "list", "--json"}) {
			t.Errorf("codex arguments = %q", got)
		}
	}
}

func TestTheHomeOfCodexIsTheOneCodexItselfUses(t *testing.T) {
	t.Parallel()
	d, _ := codexHost(t, map[string]string{"CODEX_HOME": "/elsewhere"}, fake.Reply{Stdout: warpEnabled}, "/elsewhere",
		map[string]string{"plugins/cache/mk/warp/1.0.0/hooks.json": "{"})
	findings := d.codexPluginHooks()
	if len(findings) != 1 || !strings.Contains(findings[0].Line.Detail, "in mk/warp/1.0.0/hooks.json") {
		t.Errorf("findings = %v, want the unreadable file by its place in the cache", findings)
	}
}

func TestACodexThatCannotListItsPluginsIsReported(t *testing.T) {
	t.Parallel()
	d, _ := codexHost(t, nil, fake.Reply{Stderr: "no config\nmore", ExitCode: 3}, "/home/x/.codex", nil)
	findings := d.codexPluginHooks()
	if len(findings) != 1 || findings[0].Line.Level != report.Warn || !strings.Contains(findings[0].Line.Detail, "exit 3: no config") {
		t.Errorf("findings = %v, want one WARN with what codex said", findings)
	}
}

func TestCodexIsNotAskedWhereItsHooksOpenNoWindow(t *testing.T) {
	t.Parallel()
	d, commands := codexHost(t, nil, fake.Reply{Stdout: warpEnabled}, "/home/x/.codex", nil)
	d.host.OS = machine.Linux
	if findings := d.codexPluginHooks(); len(findings) != 1 || findings[0].Line.Level != report.Info {
		t.Errorf("findings = %v, want one INFO", findings)
	}
	if calls := commands.Calls(); len(calls) != 0 {
		t.Errorf("calls = %v, want none", calls)
	}
}

func TestOneCheckPrintsOnlyItsLinesAndFailsOnAWarning(t *testing.T) {
	t.Parallel()
	cases := []struct {
		level report.Level
		text  string
		exit  int
	}{
		{report.OK, "OK   x - y\n", 0},
		{report.Info, "INFO x - y\n", 0},
		{report.Warn, "WARN x - y\n", 1},
		{report.Err, "ERR  x - y\n", 1},
	}
	for _, c := range cases {
		var out bytes.Buffer
		findings := []machine.Finding{{Line: report.Line{Level: c.level, Name: "x", Detail: "y"}}}
		if exit := printCheck(findings, &out); exit != c.exit || out.String() != c.text {
			t.Errorf("printCheck(%v) = %d, %q; want %d, %q", c.level, exit, out.String(), c.exit, c.text)
		}
	}
}

func TestACheckIsAskedForByItsName(t *testing.T) {
	t.Parallel()
	opts, err := parseArgs([]string{"--only", "codex-plugin-hooks"})
	if err != nil || opts.only != "codex-plugin-hooks" {
		t.Errorf("parseArgs = %+v, %v", opts, err)
	}
	for _, args := range [][]string{{"--only"}, {"--only", "codex-plugin-hook"}, {"--only="}} {
		if _, err := parseArgs(args); err == nil {
			t.Errorf("parseArgs(%q) accepts a check that does not exist", args)
		}
	}
}
