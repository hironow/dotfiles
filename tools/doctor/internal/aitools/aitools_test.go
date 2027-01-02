package aitools_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/aitools"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

const (
	miseRtk      = "/home/u/.local/share/mise/installs/rtk/0.50.0/rtk"
	miseHeadroom = "/home/u/.local/share/mise/installs/pypi-headroom-ai/0.38.0/bin/headroom"
	miseConfig   = "[tools]\nrtk = \"latest\"\n"
	// Trimmed answers of rtk 0.50.0 and headroom 0.38.0.
	rtkHelp = `A high-performance CLI proxy.

Usage: rtk [OPTIONS] <COMMAND>

Commands:
  ls             List directory contents with token-optimized output
  git            Git commands with compact output
                 and more of it
  proxy          Execute command without filtering but track usage
  help           Print this message or the help of the given subcommand(s)

Options:
  -v, --verbose...
`
	rtkTelemetry = `Telemetry status:
  consent:       never asked
  enabled:       no
  env override:  RTK_TELEMETRY_DISABLED=1 (blocked)
`
	proxyHelp = `Usage: headroom proxy [OPTIONS]

Options:
  --host TEXT      Host to bind to
  --port INTEGER   Port to bind to
`
	jevAnswer = `{"build_current": true, "key_source": ".config/jev/env", "key_private": true, "key_line": true,
		"proxy_command": ["headroom", "proxy", "--host", "127.0.0.1", "--port", "0"]}`
	declaration = `{"version": 1, "skills": [
		{"installed_dir": "gh", "source": "o/r", "lock_key": "gh", "skill_path": "a"},
		{"installed_dir": "music", "source": "o/r", "lock_key": "music", "skill_path": "b"}]}`
	rtkHook = `{"command": "bash \"/home/u/.claude/hooks/rtk-hook-claude.sh\""}`
)

func said(text string) machine.Answer { return machine.Answer{Found: true, Stdout: text} }

func failed(why string) machine.Answer { return machine.Answer{Found: true, ExitCode: 1, Stderr: why} }

func body(text string) aitools.Text { return aitools.Text{Body: []byte(text)} }

// settings is a complete settings.json, with this in place of its env and its
// hooks where they are given.
func settings(env, hooks string) aitools.Text {
	if env == "" {
		env = `{"RTK_TELEMETRY_DISABLED": "1", "HEADROOM_BEACON": "off", "DO_NOT_TRACK": "1"}`
	}
	if hooks == "" {
		hooks = `{"PreToolUse": [{"hooks": [` + rtkHook + `]}]}`
	}
	return body(`{"env": ` + env + `, "hooks": ` + hooks + `}`)
}

// complete is a machine where nothing is missing.
func complete() aitools.Facts {
	return aitools.Facts{
		Host:              machine.Host{OS: machine.Linux},
		Env:               aitools.TelemetryOff(),
		Rtk:               aitools.Copies{Paths: []string{miseRtk}, Version: said("rtk 0.50.0\n"), MiseWhich: said(miseRtk + "\n")},
		Headroom:          aitools.Copies{Paths: []string{miseHeadroom}, Version: said("headroom, version 0.38.0"), MiseWhich: said(miseHeadroom)},
		RtkHelp:           said(rtkHelp),
		RtkTelemetry:      said(rtkTelemetry),
		HeadroomTelemetry: said(`{"beacon_enabled": false}`),
		HeadroomProxyHelp: said(proxyHelp),
		RtkExtension:      body("// dotfiles-managed: rtk\n// Vendored from rtk 0.50.0 (`rtk init -g --agent pi`), https://x\n"),
		ClaudeHomes:       []aitools.ClaudeHome{{Folder: ".claude", Settings: settings("", "")}},
		PiExtensions:      aitools.PiExtensions(),
		CodexFiles:        []aitools.Text{body("{}"), body(`model = "gpt"`)},
		Mise: aitools.MiseConfig{
			Place: "/home/u/.config/mise/config.toml", Folder: "/home/u/.config/mise", File: "/home/u/.config/mise/config.toml",
			Live: body(miseConfig), Tracked: said(miseConfig),
		},
		Skills: aitools.SkillsStore{Declaration: body(declaration), Held: []string{"gh", "music", "mine"}},
		Jev:    said(jevAnswer),
	}
}

func shown(findings []machine.Finding) []string {
	var lines []string
	for _, finding := range findings {
		lines = append(lines, finding.Line.String())
	}
	return lines
}

// change is one thing that is different on a machine, and the one line about
// it.
type change struct {
	of   func(*aitools.Facts)
	want string
}

// wantChanges reports each machine and looks for the line about the change. All
// other lines stay as they are on the complete machine.
func wantChanges(t *testing.T, changes map[string]change) {
	t.Helper()
	before := shown(aitools.Report(complete()))
	for name, one := range changes {
		facts := complete()
		one.of(&facts)
		var different []string
		for _, line := range shown(aitools.Report(facts)) {
			if !slices.Contains(before, line) {
				different = append(different, line)
			}
		}
		if got := strings.Join(different, "\n"); got != one.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, one.want)
		}
	}
}

func TestACompleteMachineIsAllRight(t *testing.T) {
	want := []string{
		"OK   mise-config - /home/u/.config/mise/config.toml matches origin/main",
		"OK   rtk - 0.50.0 via mise",
		"OK   headroom - 0.38.0 via mise",
		"OK   rtk-pi-extension - vendored from rtk 0.50.0",
		"OK   telemetry - off switches set in this shell and 1 Claude home(s)",
		"OK   rtk-telemetry - off by rtk's own account",
		"OK   headroom-telemetry - beacon off by headroom's own account",
		"OK   rtk-guard - all 4 rtk subcommands are reviewed for the command guards",
		"OK   claude-rtk-hook - in 1 Claude home(s)",
		"OK   pi-extensions - jev-sonnet-fallback.ts, rtk.ts",
		"OK   skills-store - 2 declared skill(s) in the store",
		"OK   headroom-routing - only j-cc and its Codex workers use it",
		"OK   jev-build - built from this checkout",
		"OK   headroom-cli - headroom proxy takes --host, --port",
		"OK   headroom-proxy - not running; JEV_HEADROOM=on j-cc starts one",
		"OK   jev-key - from ~/.config/jev/env",
	}
	if got := shown(aitools.Report(complete())); !slices.Equal(got, want) {
		t.Errorf("a complete machine says\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestTheLiveMiseConfigIsThatOfOriginMain(t *testing.T) {
	const place = "/home/u/.config/mise/config.toml"
	other := func(f *aitools.Facts) { f.Mise.Live = body("[tools]\n") }
	const stale = "WARN mise-config - " + place + " differs from origin/main's: the deployed copy is stale or edited by hand -- run: just deploy"
	wantChanges(t, map[string]change{
		"another platform": {func(f *aitools.Facts) {
			f.Mise.Live = body(strings.ReplaceAll(miseConfig, "\n", "\r\n") + "\r\n")
		}, ""},
		"missing":    {func(f *aitools.Facts) { f.Mise.Live = aitools.Text{} }, "WARN mise-config - no " + place + ": no tool or [env] of this repo is active -- run: just deploy"},
		"unreadable": {func(f *aitools.Facts) { f.Mise.Live = aitools.Text{Problem: "no permission"} }, "WARN mise-config - cannot read " + place + ": no permission"},
		"no git": {
			func(f *aitools.Facts) { other(f); f.Mise.Tracked = failed("no such ref") },
			"OK   mise-config - " + place + " present, not compared (origin/main's copy is unreadable: no git, or no fetch yet)",
		},
		"no git, and the config of this checkout": {
			func(f *aitools.Facts) { f.Mise.Tracked, f.Mise.Checkout = failed("no such ref"), body(miseConfig) },
			"OK   mise-config - " + place + " matches this checkout's (origin/main's copy is unreadable: no git, or no fetch yet)",
		},
		"no git, and another config than this checkout's": {
			func(f *aitools.Facts) {
				other(f)
				f.Mise.Tracked, f.Mise.Checkout = failed("no such ref"), body(miseConfig)
			},
			"WARN mise-config - " + place + " differs from this checkout's (origin/main's copy is unreadable: no git, or no fetch yet) -- run: just deploy",
		},
		"a checkout that is ahead": {func(f *aitools.Facts) { f.Mise.Checkout = body("[other]") }, ""},
		"another config":           {other, stale},
		"a folder that is a link": {func(f *aitools.Facts) {
			other(f)
			f.Mise.Folder, f.Mise.File = "/data/mise", "/data/mise/config.toml"
		}, stale},
		"a file nobody could follow": {func(f *aitools.Facts) { other(f); f.Mise.File = "" }, stale},
		"a file that is a link": {
			func(f *aitools.Facts) { other(f); f.Mise.File = "/home/u/dotfiles/config/mise/config.toml" },
			"WARN mise-config - " + place + " differs from origin/main's and is a symlink to /home/u/dotfiles/config/mise/config.toml, " +
				"so this machine's tools and [env] are whatever that checkout holds -- put it back on main " +
				"(`just deploy` copies the file onto itself through the symlink and cannot fix it)",
		},
	})
	windows := complete()
	windows.Mise = aitools.MiseConfig{
		Place: `C:\Users\u\.config\mise\config.toml`, Folder: `C:\Users\u\.config\mise`, File: `C:\Users\u\.config\mise\config.toml`,
		Live: body("[tools]\n"), Tracked: said(miseConfig),
	}
	if got := shown(aitools.Report(windows))[0]; !strings.HasSuffix(got, "-- run: just deploy") {
		t.Errorf("a config of Windows that is no link: %s", got)
	}
}

func TestEveryCopyOnPathIsMises(t *testing.T) {
	const (
		data    = `C:\Users\u\AppData\Local\mise`
		install = data + `\installs\rtk\0.50.0\rtk.exe`
		shim    = "c:/users/u/appdata/local/mise/shims/rtk.exe"
		winget  = "C:/Users/u/AppData/Local/Microsoft/WinGet/Links/rtk.exe"
		second  = "WARN rtk - copies on PATH that mise does not manage (%s): remove them, keeping mise's (a winget package, a hand-placed ~/.local/bin copy)"
	)
	on := func(system machine.OS, which machine.Answer, paths ...string) func(*aitools.Facts) {
		return func(f *aitools.Facts) {
			f.Host.OS = system
			f.UserEnv = aitools.TelemetryOff()
			f.GitBash.Existing = []string{`C:\Program Files\Git\bin\bash.exe`}
			f.Rtk.Paths, f.Rtk.MiseWhich = paths, which
		}
	}
	line := func(facts func(*aitools.Facts)) string {
		one := complete()
		facts(&one)
		return shown(aitools.Report(one))[1]
	}
	const fine = "OK   rtk - 0.50.0 via mise"
	for name, one := range map[string]struct {
		facts func(*aitools.Facts)
		want  string
	}{
		"the shim and the install":  {on(machine.Windows, said(install), shim, install), fine},
		"the install and the shim":  {on(machine.Windows, said(install), install, shim), fine},
		"the shim alone":            {on(machine.Windows, said(install), shim), fine},
		"the shim on Linux":         {on(machine.Linux, said(miseRtk), "/home/u/.local/share/mise/shims/rtk", miseRtk), fine},
		"mise's data at the root":   {on(machine.Linux, said("/installs/rtk/1.4.0/rtk"), "/shims/rtk"), fine},
		"another shims folder":      {on(machine.Linux, said(miseRtk), "/opt/shims/rtk"), "WARN rtk - /opt/shims/rtk is not mise's: mise install rtk"},
		"a copy of winget":          {on(machine.Windows, said(install), winget, shim, install), fmt.Sprintf(second, winget)},
		"a copy of one's own":       {on(machine.Linux, said(miseRtk), "/home/u/.local/bin/rtk", miseRtk), fmt.Sprintf(second, "/home/u/.local/bin/rtk")},
		"a tool outside of mise":    {on(machine.Linux, said("/usr/bin/rtk"), "/usr/bin/other/rtk"), "WARN rtk - /usr/bin/other/rtk is not mise's: mise install rtk"},
		"nobody has it":             {on(machine.Linux, failed("")), "WARN rtk - not on PATH: mise install rtk"},
		"mise does not know it":     {on(machine.Linux, failed("not managed"), miseRtk), "WARN rtk - " + miseRtk + " is not mise's: mise install rtk"},
		"two that mise knows not":   {on(machine.Linux, failed(""), "/a/rtk", "/b/rtk"), fmt.Sprintf(second, "/a/rtk, /b/rtk")},
		"mise answers with nothing": {on(machine.Linux, said("\n"), "."), "WARN rtk - . is not mise's: mise install rtk"},
	} {
		if got := line(one.facts); got != one.want {
			t.Errorf("%s:\n got %s\nwant %s", name, got, one.want)
		}
	}
	broken := complete()
	broken.Headroom.Version = failed("no answer")
	if got := shown(aitools.Report(broken))[2]; got != "WARN headroom - does not work: exit 1: no answer" {
		t.Errorf("a tool that does not work: %s", got)
	}
}

func TestPathNamesACopyOnce(t *testing.T) {
	windows, linux := machine.Host{OS: machine.Windows}, machine.Host{OS: machine.Linux}
	files := []string{`C:\Tools\rtk.exe`, "c:/tools/./rtk", "C:/Tools/x/rtk.cmd"}
	if got := aitools.Distinct(windows, files); !slices.Equal(got, []string{files[0], files[2]}) {
		t.Errorf("on Windows: %q", got)
	}
	if got := aitools.Distinct(linux, []string{"/a/rtk", "/A/rtk", "/a//rtk"}); !slices.Equal(got, []string{"/a/rtk", "/A/rtk"}) {
		t.Errorf("on Linux: %q", got)
	}
	if got := aitools.FileNames("rtk"); !slices.Equal(got, []string{"rtk", "rtk.exe", "rtk.cmd"}) {
		t.Errorf("a folder can hold %q", got)
	}
}

func TestTheVendoredExtensionIsThatOfTheInstalledRtk(t *testing.T) {
	version := func(text string) func(*aitools.Facts) {
		return func(f *aitools.Facts) { f.Rtk.Version = said(text) }
	}
	const from = "\nWARN rtk-pi-extension - config/pi/extensions/rtk.ts is from rtk 0.50.0, installed is "
	wantChanges(t, map[string]change{
		"a newer rtk":      {version("rtk 0.51.0"), "OK   rtk - 0.51.0 via mise" + from + "0.51.0: just rtk-pi-refresh"},
		"a much newer rtk": {version("rtk 0.100.0"), "OK   rtk - 0.100.0 via mise" + from + "0.100.0: just rtk-pi-refresh"},
		"an older rtk":     {version("rtk 0.49.9"), "OK   rtk - 0.49.9 via mise" + from + "0.49.9: mise up rtk"},
		"no version":       {version("hello"), "OK   rtk - ? via mise"},
		"no file":          {func(f *aitools.Facts) { f.RtkExtension = aitools.Text{} }, "WARN rtk-pi-extension - cannot read config/pi/extensions/rtk.ts in this checkout"},
		"an unreadable file": {
			func(f *aitools.Facts) { f.RtkExtension.Problem = "no permission" },
			"WARN rtk-pi-extension - cannot read config/pi/extensions/rtk.ts in this checkout",
		},
		"no header": {
			func(f *aitools.Facts) { f.RtkExtension = body("export default 1\n") },
			"WARN rtk-pi-extension - config/pi/extensions/rtk.ts does not say from which rtk it is: just rtk-pi-refresh",
		},
	})
}

func TestTheTelemetryIsOffInEveryPlace(t *testing.T) {
	for _, missing := range aitools.TelemetryOff() {
		name, _, _ := strings.Cut(missing, "=")
		rest := slices.DeleteFunc(aitools.TelemetryOff(), func(pair string) bool { return pair == missing })
		facts := complete()
		facts.Env = slices.Concat(rest, []string{name + "=other"})
		facts.ClaudeHomes = append(facts.ClaudeHomes, aitools.ClaudeHome{Folder: ".claude-work", Settings: settings("{}", "")})
		want := "WARN telemetry - this shell lacks " + missing + " (mise env); ~/.claude-work lacks " +
			"RTK_TELEMETRY_DISABLED=1, HEADROOM_BEACON=off, DO_NOT_TRACK=1 (just sync-agents all)"
		if got := shown(aitools.Report(facts)); !slices.Contains(got, want) {
			t.Errorf("without %s it says\n%s", missing, strings.Join(got, "\n"))
		}
	}
	windows := complete()
	windows.Host.OS = machine.Windows
	if got := shown(aitools.Report(windows)); !slices.Contains(got, "WARN telemetry - Windows User env lacks RTK_TELEMETRY_DISABLED=1, HEADROOM_BEACON=off, DO_NOT_TRACK=1 (just harden-env)") {
		t.Errorf("a User env without a switch says\n%s", strings.Join(got, "\n"))
	}
	windows.UserEnv = aitools.TelemetryOff()
	if got := shown(aitools.Report(windows)); !slices.Contains(got, "OK   telemetry - off switches set in this shell and 1 Claude home(s) and the Windows User env") {
		t.Errorf("a complete User env says\n%s", strings.Join(got, "\n"))
	}
}

func TestWindowsTelemetryDistinguishesUnreadableMissingAndPersonalValues(t *testing.T) {
	facts := complete()
	facts.Host.OS = machine.Windows
	facts.UnreadableUserEnv = []string{"HEADROOM_BEACON"}
	facts.UserEnv = []string{"DO_NOT_TRACK=0"}

	const want = "WARN telemetry - cannot read Windows User env: HEADROOM_BEACON; " +
		"Windows User env lacks RTK_TELEMETRY_DISABLED=1 (just harden-env); " +
		"Windows User env has its own DO_NOT_TRACK, which just harden-env leaves alone (delete the variable first to get DO_NOT_TRACK=1 back)"
	if lines := shown(aitools.Report(facts)); !slices.Contains(lines, want) {
		t.Errorf("mixed Windows settings: want %q, got %v", want, lines)
	}
}

// harden-env writes DO_NOT_TRACK only where the User has none, so doctor sends
// nobody there to change a value.
func TestADoNotTrackThatThePersonSetIsNotSentToHardenEnv(t *testing.T) {
	const kept = "Windows User env has its own DO_NOT_TRACK, which just harden-env leaves alone (delete the variable first to get DO_NOT_TRACK=1 back)"
	for name, c := range map[string]struct {
		userEnv []string
		want    string
	}{
		"empty":   {[]string{"RTK_TELEMETRY_DISABLED=1", "HEADROOM_BEACON=off", "DO_NOT_TRACK="}, "WARN telemetry - " + kept},
		"zero":    {[]string{"RTK_TELEMETRY_DISABLED=1", "HEADROOM_BEACON=off", "DO_NOT_TRACK=0"}, "WARN telemetry - " + kept},
		"not set": {[]string{"RTK_TELEMETRY_DISABLED=1", "HEADROOM_BEACON=off"}, "WARN telemetry - Windows User env lacks DO_NOT_TRACK=1 (just harden-env)"},
		"with another gap": {
			[]string{"RTK_TELEMETRY_DISABLED=1", "HEADROOM_BEACON=", "DO_NOT_TRACK=0"},
			"WARN telemetry - Windows User env lacks HEADROOM_BEACON=off (just harden-env); " + kept,
		},
	} {
		facts := complete()
		facts.Host.OS, facts.UserEnv = machine.Windows, c.userEnv
		if got := shown(aitools.Report(facts)); !slices.Contains(got, c.want) {
			t.Errorf("%s: it does not say %q:\n%s", name, c.want, strings.Join(got, "\n"))
		}
	}
}

func TestADoNotTrackOfAClaudeHomeIsNotSentToTheSync(t *testing.T) {
	const others = `"RTK_TELEMETRY_DISABLED": "1", "HEADROOM_BEACON": "off"`
	const own = "~/.claude has its own DO_NOT_TRACK (to get DO_NOT_TRACK=1 back, take the key out of ~/.claude/settings.sync-local.json, then just sync-agents)"
	const work = "~/.claude-work has its own DO_NOT_TRACK (to get DO_NOT_TRACK=1 back, take the key out of ~/.claude-work/settings.sync-local.json, then just sync-agents all)"
	const userOwn = "Windows User env has its own DO_NOT_TRACK, which just harden-env leaves alone (delete the variable first to get DO_NOT_TRACK=1 back)"
	for name, c := range map[string]struct {
		env    string
		change func(*aitools.Facts)
		want   string
	}{
		"zero":          {env: `{` + others + `, "DO_NOT_TRACK": "0"}`, want: own},
		"empty":         {env: `{` + others + `, "DO_NOT_TRACK": ""}`, want: own},
		"not set":       {env: `{` + others + `}`, want: "~/.claude lacks DO_NOT_TRACK=1 (just sync-agents)"},
		"no rtk switch": {env: `{"HEADROOM_BEACON": "off", "DO_NOT_TRACK": "0"}`, want: "~/.claude lacks RTK_TELEMETRY_DISABLED=1 (just sync-agents); " + own},
		"another beacon": {
			env:  `{"RTK_TELEMETRY_DISABLED": "1", "HEADROOM_BEACON": "on", "DO_NOT_TRACK": "0"}`,
			want: "~/.claude lacks HEADROOM_BEACON=off (just sync-agents); " + own,
		},
		"a second home": {
			env: `{` + others + `}`,
			change: func(f *aitools.Facts) {
				f.ClaudeHomes = append(f.ClaudeHomes, aitools.ClaudeHome{Folder: ".claude-work", Settings: settings(`{`+others+`, "DO_NOT_TRACK": "0"}`, "")})
			},
			want: "~/.claude lacks DO_NOT_TRACK=1 (just sync-agents); " + work,
		},
		"the User of Windows too": {
			env: `{` + others + `, "DO_NOT_TRACK": "0"}`,
			change: func(f *aitools.Facts) {
				f.Host.OS = machine.Windows
				f.UserEnv = []string{"RTK_TELEMETRY_DISABLED=1", "HEADROOM_BEACON=off", "DO_NOT_TRACK=0"}
			},
			want: own + "; " + userOwn,
		},
	} {
		facts := complete()
		facts.ClaudeHomes[0].Settings = settings(c.env, "")
		if c.change != nil {
			c.change(&facts)
		}
		if got := shown(aitools.Report(facts)); !slices.Contains(got, "WARN telemetry - "+c.want) {
			t.Errorf("%s: it does not say %q:\n%s", name, c.want, strings.Join(got, "\n"))
		}
	}
}

func TestTheToolsAreAskedAboutTheirOwnTelemetry(t *testing.T) {
	rtk := func(answer machine.Answer) func(*aitools.Facts) {
		return func(f *aitools.Facts) { f.RtkTelemetry = answer }
	}
	headroom := func(answer machine.Answer) func(*aitools.Facts) {
		return func(f *aitools.Facts) { f.HeadroomTelemetry = answer }
	}
	const unreadable = "WARN rtk-telemetry - cannot read `rtk telemetry status`"
	const mute = "WARN headroom-telemetry - cannot read `headroom telemetry --json`"
	unnamed := strings.ReplaceAll(rtkTelemetry, "RTK_TELEMETRY_DISABLED", "SOMETHING")
	wantChanges(t, map[string]change{
		"rtk has it on":          {rtk(said(strings.ReplaceAll(rtkTelemetry, "enabled:       no", "enabled:       yes"))), "WARN rtk-telemetry - rtk reports it on: rtk telemetry disable"},
		"rtk in a new form":      {rtk(said("Telemetry: new")), unreadable},
		"rtk failed":             {rtk(machine.Answer{Found: true, ExitCode: 2, Stdout: rtkTelemetry}), unreadable},
		"headroom is broken":     {headroom(said("{")), mute},
		"headroom failed":        {headroom(machine.Answer{Found: true, ExitCode: 1, Stdout: `{"beacon_enabled": false}`}), mute},
		"headroom in a new form": {headroom(said(`{"schema_version": 3}`)), mute},
		"headroom has it on although it is told": {
			headroom(said(`{"beacon_enabled": true}`)),
			"WARN headroom-telemetry - headroom reports its beacon on although HEADROOM_BEACON=off: find its switch (headroom telemetry)",
		},
		"rtk no longer knows its switch": {
			rtk(said(unnamed)),
			"WARN rtk-telemetry - off, but this rtk no longer reports honouring RTK_TELEMETRY_DISABLED: find its switch (rtk telemetry --help) before consent turns it on",
		},
		"nobody told headroom": {func(f *aitools.Facts) {
			f.Env = []string{"RTK_TELEMETRY_DISABLED=1", "DO_NOT_TRACK=1"}
			f.HeadroomTelemetry = said(`{"beacon_enabled": true}`)
		}, "WARN telemetry - this shell lacks HEADROOM_BEACON=off (mise env)\nWARN headroom-telemetry - headroom reports its beacon on: HEADROOM_BEACON=off (mise env)"},
		"nobody told rtk": {func(f *aitools.Facts) {
			f.Env = []string{"HEADROOM_BEACON=off", "DO_NOT_TRACK=1"}
			f.RtkTelemetry = said(unnamed)
		}, "WARN telemetry - this shell lacks RTK_TELEMETRY_DISABLED=1 (mise env)"},
	})
}

func TestANewRtkSubcommandIsReviewed(t *testing.T) {
	help := func(answer machine.Answer) func(*aitools.Facts) {
		return func(f *aitools.Facts) { f.RtkHelp = answer }
	}
	const unreadable = "WARN rtk-guard - cannot read the subcommands in `rtk --help`"
	wantChanges(t, map[string]change{
		"two new ones": {
			help(said(strings.ReplaceAll(rtkHelp, "  help ", "  shell          Run it\n  exec           Run it\n  help "))),
			"WARN rtk-guard - rtk 0.50.0 has subcommands nobody has reviewed for the command guards (exec, shell): add each to the Go command guard " +
				"and doctor's rtkRunSubcommands if it runs its operands, " +
				"else to rtkFilterSubcommands (tools/doctor/internal/aitools/rtkguard.go)",
		},
		"the line ends of Windows": {help(said(strings.ReplaceAll(rtkHelp, "\n", "\r\n"))), ""},
		"another help":             {help(said("usage: something else")), unreadable},
		"an empty section":         {help(said("Commands:\n\n  ls  x\n")), unreadable},
		"no answer":                {help(machine.Answer{Found: true, ExitCode: 1, Stdout: rtkHelp}), unreadable},
	})
}

func TestEveryKindOfRtkSubcommandIsReviewed(t *testing.T) {
	for _, verb := range []string{"run", "bypass", "git", "help", "ng", "nix"} {
		facts := complete()
		facts.RtkHelp = said("Commands:\n  " + verb + "   x\n")
		if got := shown(aitools.Report(facts)); !slices.Contains(got, "OK   rtk-guard - all 1 rtk subcommands are reviewed for the command guards") {
			t.Errorf("%s is not reviewed: %s", verb, strings.Join(got, "\n"))
		}
	}
}

func TestNothingIsAskedOfAToolThatIsNotHere(t *testing.T) {
	facts := complete()
	facts.Rtk, facts.Headroom = aitools.Copies{}, aitools.Copies{}
	facts.RtkHelp, facts.RtkTelemetry = machine.Answer{}, machine.Answer{}
	facts.HeadroomTelemetry, facts.HeadroomProxyHelp = machine.Answer{}, machine.Answer{}
	for _, finding := range aitools.Report(facts) {
		if slices.Contains([]string{"rtk-guard", "rtk-telemetry", "headroom-telemetry", "headroom-cli"}, finding.Line.Name) {
			t.Errorf("it says %s", finding.Line)
		}
		if finding.Line.Name == "headroom" && finding.Line.Detail != "not on PATH: mise install pypi:headroom-ai" {
			t.Errorf("it says %s", finding.Line)
		}
	}
}

func TestEveryClaudeHomeRunsTheRtkHook(t *testing.T) {
	hook := func(command, args string) func(*aitools.Facts) {
		return func(f *aitools.Facts) {
			f.ClaudeHomes[0].Settings = settings("", `{"PreToolUse": [{"matcher": "Bash", "hooks": [{"command": `+command+`, "args": `+args+`}]}]}`)
		}
	}
	const (
		wired   = `"/home/u/.local/share/dotfiles/agent-hooks/current/claude/agent-hook"`
		missing = "WARN claude-rtk-hook - missing in ~/.claude: just sync-agents"
	)
	wantChanges(t, map[string]change{
		"agent-hook":            {hook(wired, `["claude", "pre", "--hook", "rtk"]`), ""},
		"agent-hook on Windows": {hook(`"C:\\Users\\u\\current\\claude\\agent-hook.exe"`, `["claude", "pre", "--hook", "rtk"]`), ""},
		"another hook of it":    {hook(wired, `["claude", "pre", "--hook", "command-guard"]`), missing},
		"after the call":        {hook(wired, `["claude", "post", "--hook", "rtk"]`), missing},
		"that of Codex":         {hook(wired, `["codex", "pre", "--hook", "rtk"]`), missing},
		"one word":              {hook(wired, `"claude pre --hook rtk"`), missing},
		"another program":       {hook(`"/home/u/other"`, `["claude", "pre", "--hook", "rtk"]`), missing},
		"a second home without": {func(f *aitools.Facts) {
			f.ClaudeHomes = append(f.ClaudeHomes, aitools.ClaudeHome{Folder: ".claude-work"}, aitools.ClaudeHome{Folder: ".claude-x", Settings: settings("", "{}")})
			f.Env = nil
		}, "WARN telemetry - this shell lacks RTK_TELEMETRY_DISABLED=1, HEADROOM_BEACON=off, DO_NOT_TRACK=1 (mise env); " +
			"~/.claude-work lacks RTK_TELEMETRY_DISABLED=1, HEADROOM_BEACON=off, DO_NOT_TRACK=1 (just sync-agents all)\n" +
			"WARN claude-rtk-hook - missing in ~/.claude-work, ~/.claude-x: just sync-agents all"},
		"only ~/.claude without, beside a second home that has it": {func(f *aitools.Facts) {
			f.ClaudeHomes[0].Settings = settings("", "{}")
			f.ClaudeHomes = append(f.ClaudeHomes, aitools.ClaudeHome{Folder: ".claude-work", Settings: settings("", "")})
		}, "OK   telemetry - off switches set in this shell and 2 Claude home(s)\n" +
			"WARN claude-rtk-hook - missing in ~/.claude: just sync-agents"},
		"no home": {
			func(f *aitools.Facts) { f.ClaudeHomes = nil },
			"OK   telemetry - off switches set in this shell\nINFO claude-rtk-hook - this machine has no Claude home whose settings can be read",
		},
	})
}

func TestAHomeWhoseSettingsCannotBeReadIsNamedAndNotJudged(t *testing.T) {
	facts := complete()
	facts.ClaudeHomes = append(facts.ClaudeHomes,
		aitools.ClaudeHome{Folder: ".claude-a", Settings: aitools.Text{Problem: "no permission"}},
		aitools.ClaudeHome{Folder: ".claude-b", Settings: body(`{"env": `)})
	got := strings.Join(shown(aitools.Report(facts)), "\n")
	for _, want := range []string{
		"WARN claude-settings - cannot read ~/.claude-a/settings.json: no permission\n",
		"WARN claude-settings - cannot read ~/.claude-b/settings.json: ",
		"OK   claude-rtk-hook - in 1 Claude home(s)\n",
		"OK   telemetry - off switches set in this shell and 1 Claude home(s)\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("it does not say %q:\n%s", want, got)
		}
	}
}

func TestOnlyJccGoesThroughHeadroom(t *testing.T) {
	const why = " through a local proxy, so plain claude/codex fail while it is down (and Claude loses Remote Control): "
	address := func(url string) func(*aitools.Facts) {
		return func(f *aitools.Facts) {
			f.ClaudeHomes[0].Settings = settings(`{"RTK_TELEMETRY_DISABLED": "1", "HEADROOM_BEACON": "off", "DO_NOT_TRACK": 1, "ANTHROPIC_BASE_URL": "`+url+`"}`, "")
		}
	}
	// What a Claude home that headroom unwrap does not reach is told to remove.
	byHand := func(folder string) string {
		return "remove only Headroom's headroom-init-claude hooks and proxy URL (env.ANTHROPIC_BASE_URL) from ~/" +
			folder + "/settings.json and its proxy URL from ~/" + folder +
			"/settings.sync-local.json if present (headroom unwrap claude reaches ~/.claude only)"
	}
	const claude = "WARN headroom-routing - headroom init/wrap routes ~/.claude" + why + "headroom unwrap claude, then just sync-agents"
	const codex = "WARN headroom-routing - headroom init/wrap routes ~/.codex" + why + "headroom unwrap codex, then just sync-agents all"
	// `headroom unwrap codex` rewrites ~/.codex/config.toml and nothing else, so
	// the hook that `headroom init codex` wrote into hooks.json stays behind and
	// the next doctor says the same again (headroom 0.46.0, #904).
	const codexByHand = "take the hook whose command holds headroom-init-codex out of ~/.codex/hooks.json" +
		" (headroom unwrap codex reaches config.toml only)"
	const codexHooks = "WARN headroom-routing - headroom init/wrap routes ~/.codex" + why +
		codexByHand + ", then just sync-agents all"
	wantChanges(t, map[string]change{
		"an address of this machine": {address("http://127.0.0.1:8787"), claude},
		"its name":                   {address("http://localhost:8787"), claude},
		"another address":            {address("https://api.example"), ""},
		"the mark of headroom init": {func(f *aitools.Facts) {
			f.ClaudeHomes[0].Settings = settings("", `{"PreToolUse": [{"hooks": [`+rtkHook+`]}], "SessionStart": [{"hooks": [{"command": "headroom init hook ensure --marker headroom-init-claude"}]}]}`)
		}, claude},
		"hooks of Codex": {func(f *aitools.Facts) { f.CodexFiles[0] = body(`{"hooks": {"x": "headroom-init-codex"}}`) }, codexHooks},
		"a custom Codex home is outside sync": {func(f *aitools.Facts) {
			f.Env = append(f.Env, "CODEX_HOME=/codex")
			f.CodexFiles[0] = body("headroom-init-codex")
		}, "WARN headroom-routing - headroom init/wrap routes /codex" + why +
			"take the hook whose command holds headroom-init-codex out of /codex/hooks.json (headroom unwrap codex reaches config.toml only)"},
		"the config of Codex": {func(f *aitools.Facts) {
			f.CodexFiles[1] = body("# --- Headroom init provider ---\nopenai_base_url = 1\n")
		}, codex},
		"both of them": {func(f *aitools.Facts) {
			address("http://localhost")(f)
			f.CodexFiles[0] = body("headroom-init-codex")
		}, "WARN headroom-routing - headroom init/wrap routes ~/.claude, ~/.codex" + why +
			"headroom unwrap claude and " + codexByHand + ", then just sync-agents all"},
		"both Codex files": {func(f *aitools.Facts) {
			f.CodexFiles[0] = body("headroom-init-codex")
			f.CodexFiles[1] = body("# --- Headroom init provider ---")
		}, "WARN headroom-routing - headroom init/wrap routes ~/.codex" + why +
			"headroom unwrap codex and " + codexByHand + ", then just sync-agents all"},
		// `headroom unwrap claude` reaches ~/.claude and no other home, so a home
		// besides it is told what to take out of its own settings (#904).
		"a second Claude home that routes": {func(f *aitools.Facts) {
			routed := settings(`{"RTK_TELEMETRY_DISABLED": "1", "HEADROOM_BEACON": "off", "DO_NOT_TRACK": "1", "ANTHROPIC_BASE_URL": "http://127.0.0.1:8787"}`, "")
			f.ClaudeHomes = append(f.ClaudeHomes, aitools.ClaudeHome{Folder: ".claude-work", Settings: routed})
		}, "OK   telemetry - off switches set in this shell and 2 Claude home(s)\n" +
			"OK   claude-rtk-hook - in 2 Claude home(s)\n" +
			"WARN headroom-routing - headroom init/wrap routes ~/.claude-work" + why + byHand(".claude-work") +
			", then just sync-agents all"},
		"the home of headroom and a second one, both routing": {func(f *aitools.Facts) {
			address("http://127.0.0.1:8787")(f)
			routed := settings(`{"RTK_TELEMETRY_DISABLED": "1", "HEADROOM_BEACON": "off", "DO_NOT_TRACK": "1", "ANTHROPIC_BASE_URL": "http://127.0.0.1:8787"}`, "")
			f.ClaudeHomes = append(f.ClaudeHomes, aitools.ClaudeHome{Folder: ".claude-work", Settings: routed})
		}, "OK   telemetry - off switches set in this shell and 2 Claude home(s)\n" +
			"OK   claude-rtk-hook - in 2 Claude home(s)\n" +
			"WARN headroom-routing - headroom init/wrap routes ~/.claude, ~/.claude-work" + why +
			"headroom unwrap claude and " + byHand(".claude-work") + ", then just sync-agents all"},
		"a config that nobody may read": {
			func(f *aitools.Facts) { f.CodexFiles[1] = aitools.Text{Problem: "no permission"} },
			"WARN headroom-routing - cannot read ~/.codex/config.toml: no permission",
		},
		"hooks that nobody may read, and a config that routes": {func(f *aitools.Facts) {
			f.CodexFiles = []aitools.Text{{Problem: "no permission"}, body("headroom-init-codex")}
		}, "WARN headroom-routing - cannot read ~/.codex/hooks.json: no permission\n" + codex},
	})
	if got := aitools.CodexFiles(); !slices.Equal(got, []string{"hooks.json", "config.toml"}) {
		t.Errorf("the files of Codex are %q", got)
	}
}

func TestWhatPiAndTheSkillsStoreLack(t *testing.T) {
	const missing = "%d of %d declared skill(s) missing from the store (%s): run: just restore-skills-lock"
	many := func(f *aitools.Facts) {
		var records []string
		for i := range 5 {
			records = append(records, fmt.Sprintf(`{"installed_dir": "s%d", "source": "o/r", "lock_key": "k", "skill_path": "p"}`, 5-i))
		}
		f.Skills = aitools.SkillsStore{Declaration: body(`{"version": 1, "skills": [` + strings.Join(records, ",") + `]}`), Held: []string{"s2"}}
	}
	const unreadable = "WARN skills-store - cannot read dump/harness/skill-lock.json: missing, or not the expected shape"
	wantChanges(t, map[string]change{
		"no extension":     {func(f *aitools.Facts) { f.PiExtensions = nil }, "WARN pi-extensions - missing jev-sonnet-fallback.ts, rtk.ts: just pi-extensions-install"},
		"one extension":    {func(f *aitools.Facts) { f.PiExtensions = []string{"jev-sonnet-fallback.ts"} }, "WARN pi-extensions - missing rtk.ts: just pi-extensions-install"},
		"an empty store":   {func(f *aitools.Facts) { f.Skills.Held = nil }, "WARN skills-store - " + fmt.Sprintf(missing, 2, 2, "gh, music")},
		"many are missing": {many, "WARN skills-store - " + fmt.Sprintf(missing, 4, 5, "s1, s3, s4, +1 more")},
		"three of them": {
			func(f *aitools.Facts) { many(f); f.Skills.Held = []string{"s2", "s3"} },
			"WARN skills-store - " + fmt.Sprintf(missing, 3, 5, "s1, s4, s5"),
		},
		"no declaration":    {func(f *aitools.Facts) { f.Skills.Declaration = aitools.Text{} }, unreadable},
		"a new declaration": {func(f *aitools.Facts) { f.Skills.Declaration = body(`{"version": 1, "skills": [{"name": "x"}]}`) }, unreadable},
	})
}

func TestTheShellIsToldWhereToLook(t *testing.T) {
	const home = "/home/u"
	for set, want := range map[string]string{
		"PATH=/bin":             "/home/u/.config/mise/config.toml",
		"XDG_CONFIG_HOME=/xdg":  "/xdg/mise/config.toml",
		"MISE_CONFIG_DIR=/mise": "/mise/config.toml",
		"XDG_CONFIG_HOME=/xdg,MISE_CONFIG_DIR=/mise": "/mise/config.toml",
		"XDG_CONFIG_HOME=,MISE_CONFIG_DIR=":          "/home/u/.config/mise/config.toml",
	} {
		if got := aitools.MisePlace(strings.Split(set, ","), home); got != want {
			t.Errorf("with %s mise reads %s, want %s", set, got, want)
		}
	}
	for system, want := range map[machine.OS]string{machine.Windows: "output/jev/jev.exe", machine.Darwin: "output/jev/jev"} {
		if got := aitools.Jev(machine.Host{OS: system}); got != want {
			t.Errorf("on %s jev is %s, want %s", system, got, want)
		}
	}
	if got := aitools.TelemetryVariables(); !slices.Equal(got, []string{"RTK_TELEMETRY_DISABLED", "HEADROOM_BEACON", "DO_NOT_TRACK"}) {
		t.Errorf("the switches are %q", got)
	}
	if got := (aitools.Copies{Paths: []string{"/a/rtk", "/b/rtk"}}).First(); got != "/a/rtk" {
		t.Errorf("a shell runs %s", got)
	}
	if got := (aitools.Copies{}).First(); got != "" {
		t.Errorf("without a copy a shell runs %s", got)
	}
}

func TestWithoutTheDeclarationNoHomeIsChecked(t *testing.T) {
	facts := complete()
	facts.ClaudeHomes, facts.HomesProblem = nil, "no such file"
	if got := shown(aitools.Report(facts)); !slices.Contains(got, "WARN claude-homes - no Claude home was checked: no such file") {
		t.Errorf("it says %q", got)
	}
}
