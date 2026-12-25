package codexhooks

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

func TestOnlyACommandThatStartsWithAFileRunsItDirectly(t *testing.T) {
	t.Parallel()
	cases := []struct {
		command string
		want    bool
	}{
		{"${CLAUDE_PLUGIN_ROOT}/scripts/on-stop.sh", true},
		{`"${CLAUDE_PLUGIN_ROOT}/hooks/check-agy.sh"`, true},
		{"./scripts/post_write_figma_parity_check.sh", true},
		{`C:\tools\hook.bat`, true},
		{`"C:\Program Files\tools\hook.bat" --now`, true},
		{"$HOOK --now", true},
		{"on-stop.sh", true},
		{"On-Stop.PY now", true},
		{"  ./x.sh  ", true},
		{`node "${CLAUDE_PLUGIN_ROOT}/hooks/x.mjs"`, false},
		{`bash "${CLAUDE_PLUGIN_ROOT}/hooks/x.sh"`, false},
		{"python3 hooks/x.py", false},
		{`powershell -NoProfile -File "x.ps1"`, false},
		{`"C:\Program Files\nodejs\node.exe" x.js`, false},
		{"/usr/bin/env.sh/Node x.js", false},
		{"rtk hook codex", false},
		{"node\thooks/x.mjs", false},
		{"   ", false},
		{`"`, false},
	}
	for _, c := range cases {
		if got := runsFileDirectly(c.command); got != c.want {
			t.Errorf("runsFileDirectly(%q) = %v, want %v", c.command, got, c.want)
		}
	}
}

// onStop is a hooks file with one command for one event.
func onStop(command string) string {
	return `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":` + command + `}]}]}}`
}

const script = `"${PLUGIN_ROOT}/on-stop.sh"`

func said(text string) machine.Answer { return machine.Answer{Found: true, Stdout: text} }

// windowsWith is a Windows host with Codex, one enabled plugin warp@mk and one
// disabled plugin off@mk.
func windowsWith(files ...File) []report.Line {
	facts := Facts{
		Listing: said(`{"installed":[{"pluginId":"warp@mk","enabled":true},{"pluginId":"off@mk","enabled":false}],"available":[]}`),
		Files:   files,
	}
	return linesOf(Report(machine.Host{OS: machine.Windows}, facts))
}

func linesOf(findings []machine.Finding) []report.Line {
	var lines []report.Line
	for _, finding := range findings {
		lines = append(lines, finding.Line)
	}
	return lines
}

func only(t *testing.T, lines []report.Line, level report.Level, parts ...string) {
	t.Helper()
	if len(lines) != 1 || lines[0].Level != level || lines[0].Name != "codex-plugin-hooks" {
		t.Fatalf("lines = %v, want one %v codex-plugin-hooks", lines, level)
	}
	for _, part := range parts {
		if !strings.Contains(lines[0].Detail, part) {
			t.Errorf("detail = %q, want %q in it", lines[0].Detail, part)
		}
	}
}

func TestAnEnabledPluginWithAScriptHookIsAWarning(t *testing.T) {
	t.Parallel()
	file := File{Marketplace: "mk", Plugin: "warp", Path: "p", Text: []byte(`{"hooks":{
		"Stop":[{"hooks":[{"command":"./b.sh"},{"command":"./c.sh"}]}],
		"SessionStart":[{"hooks":[{"command":"node x.mjs"}]}],
		"PostToolUse":[{"hooks":[{"command":"./b.sh"}]}]}}`)}
	only(t, windowsWith(file), report.Warn, "warp@mk", "(PostToolUse, Stop)", "CODEX_BANNED", "just deploy")
}

func TestABareEventMapIsReadToo(t *testing.T) {
	t.Parallel()
	bare := File{Marketplace: "mk", Plugin: "warp", Text: []byte(
		`{"description":"no event","Stop":[{"hooks":[{"command":"./x.sh"}]}]}`)}
	only(t, windowsWith(bare), report.Warn, "warp@mk", "(Stop)")
}

func TestAFileWrittenForPeopleIsReadToo(t *testing.T) {
	t.Parallel()
	pretty := File{Marketplace: "mk", Plugin: "warp", Text: []byte(`{
  "hooks" : {
    "Stop" :
      [
        { "hooks" : [ { "command" : "./x.sh" } ] }
      ]
  }
}`)}
	only(t, windowsWith(pretty), report.Warn, "warp@mk", "(Stop)")
}

func TestAPluginIsNamedOnceForAllItsCachedVersions(t *testing.T) {
	t.Parallel()
	first := File{Marketplace: "mk", Plugin: "warp", Path: "1", Text: []byte(onStop(script))}
	second := File{Marketplace: "mk", Plugin: "warp", Path: "2", Text: []byte(onStop(script))}
	only(t, windowsWith(first, second), report.Warn, "warp@mk")
}

func TestHooksThatOpenNoWindowAreFine(t *testing.T) {
	t.Parallel()
	cases := map[string]File{
		"an interpreter":        {Marketplace: "mk", Plugin: "warp", Text: []byte(onStop(`"node x.mjs"`))},
		"a command for Windows": {Marketplace: "mk", Plugin: "warp", Text: []byte(`{"hooks":{"Stop":[{"hooks":[{"command":"./b.sh","commandWindows":"powershell -File b.ps1"}]}]}}`)},
		"no command":            {Marketplace: "mk", Plugin: "warp", Text: []byte(`{"hooks":{"Stop":[{"hooks":[{"type":"prompt"}]}]}}`)},
		"a disabled plugin":     {Marketplace: "mk", Plugin: "off", Text: []byte(onStop(script))},
		"only a cached copy":    {Marketplace: "other", Plugin: "warp", Text: []byte(onStop(script))},
	}
	for name, file := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			only(t, windowsWith(file), report.OK)
		})
	}
}

func TestAHooksFileThatCannotBeReadIsNamed(t *testing.T) {
	t.Parallel()
	cases := map[string]File{
		"no permission":    {Marketplace: "mk", Plugin: "warp", Path: "cache/warp/hooks.json", Problem: "access denied"},
		"not JSON":         {Marketplace: "mk", Plugin: "warp", Path: "cache/warp/hooks.json", Text: []byte("{")},
		"not a map":        {Marketplace: "mk", Plugin: "warp", Path: "cache/warp/hooks.json", Text: []byte("[]")},
		"no map of events": {Marketplace: "mk", Plugin: "warp", Path: "cache/warp/hooks.json", Text: []byte(`{"hooks":[]}`)},
		"an odd group":     {Marketplace: "mk", Plugin: "warp", Path: "cache/warp/hooks.json", Text: []byte(`{"hooks":{"Stop":["x"]}}`)},
	}
	for name, file := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			only(t, windowsWith(file), report.Warn, "warp@mk", "cache/warp/hooks.json", file.Problem)
		})
	}
	t.Run("of a plugin that is off", func(t *testing.T) {
		t.Parallel()
		only(t, windowsWith(File{Marketplace: "mk", Plugin: "off", Problem: "access denied"}), report.OK)
	})
}

func TestAnUnreadableFileDoesNotHideAHookOfAnotherVersion(t *testing.T) {
	t.Parallel()
	lines := windowsWith(
		File{Marketplace: "mk", Plugin: "warp", Path: "1", Problem: "access denied"},
		File{Marketplace: "mk", Plugin: "warp", Path: "2", Text: []byte(onStop(script))},
		File{Marketplace: "mk", Plugin: "warp", Path: "3", Problem: "access denied"})
	if len(lines) != 3 {
		t.Fatalf("lines = %v, want two unreadable files and one hook", lines)
	}
}

func TestAListThatCodexDidNotGiveIsNotAPass(t *testing.T) {
	t.Parallel()
	cases := map[string]Facts{
		"it failed": {Listing: machine.Answer{
			Found: true, ExitCode: 1, Stdout: `{"installed":[]}`, Stderr: "no such command",
		}},
		"it is not JSON": {Listing: said("Updating ...")},
		"it has no list": {Listing: said(`{"available":[]}`)},
	}
	for name, facts := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			only(t, linesOf(Report(machine.Host{OS: machine.Windows}, facts)), report.Warn,
				"codex plugin list --json", facts.Listing.Stderr)
		})
	}
}

func TestNoPluginAtAllIsFine(t *testing.T) {
	t.Parallel()
	facts := Facts{Listing: said(`{"installed":[]}`)}
	only(t, linesOf(Report(machine.Host{OS: machine.Windows}, facts)), report.OK)
}

func TestAHostWithoutWindowsOrWithoutCodexIsOnlyANote(t *testing.T) {
	t.Parallel()
	for _, os := range []machine.OS{machine.Linux, machine.Darwin} {
		only(t, linesOf(Report(machine.Host{OS: os}, Facts{Listing: said("{}")})), report.Info, "not Windows")
	}
	only(t, linesOf(Report(machine.Host{OS: machine.Windows}, Facts{})), report.Info, "codex not on PATH")
}

func TestAFileIsNamedAfterItsPlaceInTheCache(t *testing.T) {
	t.Parallel()
	file := FileAt("mk/warp/1.0.0/hooks/hooks.json", []byte("x"), "p")
	if file.Marketplace != "mk" || file.Plugin != "warp" || file.Path != "mk/warp/1.0.0/hooks/hooks.json" ||
		string(file.Text) != "x" || file.Problem != "p" {
		t.Errorf("FileAt() = %+v", file)
	}
	for configured, want := range map[string]string{"": "/home/x/.codex/plugins/cache", "/elsewhere": "/elsewhere/plugins/cache"} {
		if got := Cache(configured, "/home/x"); got != want {
			t.Errorf("Cache(%q) = %q, want %q", configured, got, want)
		}
	}
}

func TestTheFilesAreJudgedInTheOrderOfTheirPlaces(t *testing.T) {
	t.Parallel()
	lines := windowsWith(
		File{Marketplace: "mk", Plugin: "warp", Path: "b", Problem: "second"},
		File{Marketplace: "mk", Plugin: "warp", Path: "a", Problem: "first"})
	if len(lines) != 2 || !strings.Contains(lines[0].Detail, "first") {
		t.Errorf("lines = %v, want them sorted", lines)
	}
	// Folder by folder: the hooks folder of a version comes before a file
	// beside it, whatever sorts first as text.
	beside := File{Marketplace: "mk", Plugin: "warp", Path: "mk/warp/1/hooks.json", Problem: "beside"}
	inside := File{Marketplace: "mk", Plugin: "warp", Path: "mk/warp/1/hooks/hooks.json", Problem: "inside"}
	lines = windowsWith(beside, inside)
	if len(lines) != 2 || !strings.Contains(lines[0].Detail, "inside") {
		t.Errorf("lines = %v, want the hooks folder first", lines)
	}
}
