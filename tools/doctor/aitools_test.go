package main

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/aitools"
	"github.com/hironow/dotfiles/tools/doctor/internal/diagnosis"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

const (
	oneClaudeHome = `{"homes": [
		{"key": "p", "folder": ".claude", "kind": "claude", "skills": true},
		{"key": "w", "folder": ".claude-work", "kind": "claude", "skills": true},
		{"key": "x", "folder": ".codex", "kind": "codex", "skills": true}]}`
	oneSkill = `{"version": 1, "skills": [{"installed_dir": "gh", "source": "o/r", "lock_key": "gh", "skill_path": "a"}]}`
	wired    = `{"env": {"RTK_TELEMETRY_DISABLED": "1", "HEADROOM_BEACON": "off", "DO_NOT_TRACK": "1"},
		"hooks": {"PreToolUse": [{"hooks": [{"command": "bash rtk-hook-claude.sh"}]}]}}`
)

// equipped is a machine whose AI tooling is complete, with the checkout at
// /checkout and the home at /home/x.
func equipped() *rig {
	r := newRig(map[string]string{
		"/bin/rtk": "", "/bin/headroom": "",
		"/checkout/config/pi/extensions/rtk.ts":               "// Vendored from rtk 0.50.0 (x)",
		"/checkout/dump/harness/agent-homes.json":             oneClaudeHome,
		"/checkout/dump/harness/skill-lock.json":              oneSkill,
		"/home/x/.agents/skills/gh/SKILL.md":                  "",
		"/home/x/.claude/settings.json":                       wired,
		"/home/x/.codex/config.toml":                          "",
		"/home/x/.config/mise/config.toml":                    "[tools]",
		"/home/x/.pi/agent/extensions/rtk.ts":                 "",
		"/home/x/.pi/agent/extensions/jev-sonnet-fallback.ts": "",
	})
	r.root = "/checkout"
	r.environ = append(aitools.TelemetryOff(), "PATH=/bin")
	r.commands.Install("mise", fake.Reply{})
	for _, tool := range []string{"rtk", "headroom"} {
		place := filepath.FromSlash("/bin/" + tool)
		r.commands.Install(place, fake.Reply{Stdout: tool + " 0.50.0"})
		r.commands.Answer("mise", []string{"which", tool}, fake.Reply{Stdout: place + "\n"})
	}
	rtk, headroom := filepath.FromSlash("/bin/rtk"), filepath.FromSlash("/bin/headroom")
	r.commands.Answer(rtk, []string{"--help"}, fake.Reply{Stdout: "Commands:\n  ls  x\n"})
	r.commands.Answer(rtk, []string{"telemetry", "status"}, fake.Reply{Stdout: "enabled: no\nenv override: RTK_TELEMETRY_DISABLED=1\n"})
	r.commands.Answer(headroom, []string{"telemetry", "--json"}, fake.Reply{Stdout: `{"beacon_enabled": false}`})
	r.commands.Answer(headroom, []string{"proxy", "--help"}, fake.Reply{Stdout: "  --port INTEGER  x\n"})
	r.commands.Install("git", fake.Reply{Stdout: "[tools]\n"})
	r.commands.Install(filepath.FromSlash("/checkout/output/jev/jev"), fake.Reply{
		Stdout: `{"build_current": true, "key_source": "environment", "key_line": true, "proxy_command": ["headroom", "--port", "0"]}`,
	})
	return r
}

// without takes a file or a folder away from this machine.
func (r *rig) without(name string) { _ = r.files.Remove(name) }

// tooling are the lines of the check ai-tools.
func tooling(r *rig) []report.Line {
	var lines []report.Line
	for _, finding := range diagnosis.AiToolLines(r.aiTooling()) {
		lines = append(lines, finding.Line)
	}
	return lines
}

func TestAnEquippedMachineHasNothingToWarnAbout(t *testing.T) {
	t.Parallel()
	lines := tooling(equipped())
	for _, line := range lines {
		if line.Level != report.OK && line.Level != report.Info {
			t.Errorf("it says %s", line)
		}
	}
	if len(lines) < 15 {
		t.Errorf("only %d checks spoke: %v", len(lines), lines)
	}
}

func TestEachPlaceThatIsReadReachesItsLine(t *testing.T) {
	t.Parallel()
	for name, c := range map[string]struct {
		change func(r *rig)
		want   string
	}{
		"mise config of another place": {func(r *rig) { r.environ = append(r.environ, "MISE_CONFIG_DIR=/elsewhere") }, "WARN mise-config - no "},
		"mise config through a link": {func(r *rig) {
			r.commands.Install("git", fake.Reply{Stdout: "[other]"})
			r.files.Link("/home/x/.config/mise/config.toml", "/old/config.toml")
			r.files.Put("/old/config.toml", "[tools]")
		}, "is a symlink to " + filepath.FromSlash("/old/config.toml")},
		"a copy that nobody may start": {func(r *rig) { r.environ[len(r.environ)-1] = "PATH=/usr" }, "WARN rtk - not on PATH"},
		"another home of Pi":           {func(r *rig) { r.environ = append(r.environ, "PI_CODING_AGENT_DIR=/pi") }, "WARN pi-extensions - missing"},
		"the default Codex home set explicitly": {func(r *rig) {
			r.environ = append(r.environ, "CODEX_HOME=/home/x/.codex")
			r.files.Put("/home/x/.codex/config.toml", "# --- Headroom init provider ---")
		}, "headroom unwrap codex, then just sync-agents all"},
		"another home of Codex": {func(r *rig) {
			r.environ = append(r.environ, "CODEX_HOME=/codex")
			r.files.Put("/codex/hooks.json", "headroom-init-codex")
		}, "WARN headroom-routing - headroom init/wrap routes /codex"},
		"a second Claude home":        {func(r *rig) { r.files.Put("/home/x/.claude-work/settings.json", "{}") }, "WARN claude-rtk-hook - missing in ~/.claude-work"},
		"no declaration of the homes": {func(r *rig) { r.root = "/other" }, "WARN claude-homes - no Claude home was checked: "},
		"a declaration nobody can read": {
			func(r *rig) { r.files.Put("/checkout/dump/harness/agent-homes.json", "{}") },
			"WARN claude-homes - no Claude home was checked: cannot read dump/harness/agent-homes.json",
		},
		"a skill that is not in the store": {func(r *rig) { r.home = "/home/y" }, "WARN skills-store - 1 of 1"},
		"a skill whose link leads nowhere": {func(r *rig) {
			r.without("/home/x/.agents/skills/gh")
			r.files.Link("/home/x/.agents/skills/gh", "/gone/gh")
		}, "WARN skills-store - 1 of 1"},
		"a skill that is only a file": {func(r *rig) {
			r.without("/home/x/.agents/skills/gh")
			r.files.Put("/home/x/.agents/skills/gh", "")
		}, "WARN skills-store - 1 of 1"},
		"a skill through a link": {func(r *rig) {
			r.without("/home/x/.agents/skills/gh")
			r.files.Link("/home/x/.agents/skills/gh", "/work/gh")
			r.files.Put("/work/gh/SKILL.md", "")
		}, "OK   skills-store - 1 declared"},
		"an extension of Pi that is a folder": {func(r *rig) {
			r.without("/home/x/.pi/agent/extensions/rtk.ts")
			r.files.Put("/home/x/.pi/agent/extensions/rtk.ts/old.ts", "")
		}, "WARN pi-extensions - missing rtk.ts"},
		"a Claude home that is only a file": {func(r *rig) { r.files.Put("/home/x/.claude-work", "") }, "OK   claude-rtk-hook - in 1 Claude home(s)"},
		"two names of one install": {func(r *rig) {
			r.commands.Answer("mise", []string{"which", "rtk"}, fake.Reply{Stdout: "/mise/installs/rtk/1.0.0/rtk"})
			r.files.Put("/bin/rtk.cmd", "")
		}, "WARN rtk - " + filepath.FromSlash("/bin/rtk") + " is not mise's: mise install rtk"},
		"a config of Codex that nobody may read": {func(r *rig) {
			r.without("/home/x/.codex/config.toml")
			r.files.Put("/home/x/.codex/config.toml/x", "")
		}, "WARN headroom-routing - cannot read ~/.codex/config.toml: "},
		"the mise config of this checkout": {func(r *rig) {
			r.commands.Install("git", fake.Reply{ExitCode: 128})
			r.files.Put("/checkout/config/mise/config.toml", "[tools]")
		}, " matches this checkout's "},
	} {
		r := equipped()
		c.change(r)
		if lines := tooling(r); !slices.ContainsFunc(lines, func(line report.Line) bool { return strings.Contains(line.String(), c.want) }) {
			t.Errorf("%s: nothing says %q: %v", name, c.want, lines)
		}
	}
}

func TestUnreadableWindowsTelemetryIsNotReportedAsMissing(t *testing.T) {
	t.Parallel()
	r := equipped()
	r.host.OS = machine.Windows
	r.registry.Set(port.User, "DO_NOT_TRACK", "0")
	r.registry.Fail(port.User, errors.New("access denied"))

	const want = "WARN telemetry - cannot read Windows User env: RTK_TELEMETRY_DISABLED, HEADROOM_BEACON, DO_NOT_TRACK"
	if lines := tooling(r); !slices.ContainsFunc(lines, func(line report.Line) bool { return line.String() == want }) {
		t.Errorf("unreadable registry: want %q, got %v", want, lines)
	}
}

func TestOnWindowsTheRegistryAndTheGitBashAreReadToo(t *testing.T) {
	t.Parallel()
	const bash = `C:\Users\x\scoop\apps\git\current\bin\bash.exe`
	r := equipped()
	r.host.OS, r.home = machine.Windows, `C:\Users\x`
	r.files.Put(bash, "")
	r.registry.Set(port.User, "RTK_TELEMETRY_DISABLED", "1")
	lines := tooling(r)
	for _, want := range []string{
		"Windows User env lacks HEADROOM_BEACON=off, DO_NOT_TRACK=1 (just harden-env)",
		"just harden-env (sets CLAUDE_CODE_GIT_BASH_PATH=" + bash + " for the User)",
	} {
		if !slices.ContainsFunc(lines, func(line report.Line) bool { return strings.Contains(line.Detail, want) }) {
			t.Errorf("nothing says %q: %v", want, lines)
		}
	}

	r.registry.Set(port.User, "DO_NOT_TRACK", "")
	if want := "Windows User env has its own DO_NOT_TRACK"; !slices.ContainsFunc(tooling(r), func(line report.Line) bool { return strings.Contains(line.Detail, want) }) {
		t.Errorf("an empty DO_NOT_TRACK: nothing says %q", want)
	}

	if got, err := r.gitBashToSet(); err != nil || got != bash {
		t.Errorf("harden-env should set %q, %v; want %q", got, err, bash)
	}
	r.registry.Set(port.Machine, aitools.GitBashVariable, bash)
	if got, err := r.gitBashToSet(); err != nil || got != "" {
		t.Errorf("with a value of the Machine it should set %q, %v; want nothing", got, err)
	}
	r.registry.Set(port.Machine, aitools.GitBashVariable, "")
	r.registry.Set(port.User, aitools.GitBashVariable, `D:\mine\bash.exe`)
	if got, err := r.gitBashToSet(); err != nil || got != "" {
		t.Errorf("over a value of a person it should set %q, %v; want nothing", got, err)
	}
	for _, scope := range []port.Scope{port.User, port.Machine} {
		closed := equipped()
		closed.registry.Fail(scope, errors.New("no access"))
		if got, err := closed.gitBashToSet(); err == nil {
			t.Errorf("a %s environment that cannot be read gave %q", scope, got)
		}
	}
}

func TestOnlyAnAgentOnPathIsCheckedByItsOwnTools(t *testing.T) {
	t.Parallel()
	r := equipped()
	r.commands.Install("claude", fake.Reply{})
	program := filepath.FromSlash("/checkout/output/doctor/agent-plugins")
	r.commands.Install(program, fake.Reply{Stdout: "WARN claude-plugins - one is missing\n", ExitCode: 1})
	var got []string
	for _, line := range tooling(r) {
		if strings.HasPrefix(line.Name, "claude-plugins") || strings.HasPrefix(line.Name, "codex-") {
			got = append(got, line.String())
		}
	}
	want := []string{"WARN claude-plugins - one is missing", "WARN claude-plugins - one is missing", "INFO codex-hooks - codex not on PATH; skipped"}
	if !slices.Equal(got, want) {
		t.Errorf("it says %q, want %q", got, want)
	}
	for _, call := range r.commands.Calls() {
		if call.Name == "uv" || call.Name == "codex" {
			t.Errorf("it ran %+v without a codex", call)
		}
	}
}
