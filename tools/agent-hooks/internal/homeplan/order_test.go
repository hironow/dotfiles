package homeplan_test

import (
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/homeplan"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/hookown"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

var (
	place   = switchjournal.Place{OS: "linux", Binary: "agent-hook", Data: "/d/dotfiles/agent-hooks", State: "/s"}
	windows = switchjournal.Place{OS: "windows", Binary: "agent-hook.exe", Data: `C:\d`, State: `C:\s`}
)

// at is the machine of a case.
func (tb table) at(c planCase) switchjournal.Place {
	if strings.HasPrefix(tb.Homes[c.Home].Directory, "C:") {
		return windows
	}
	return place
}

// order is a case's order: what the shell would have gathered for it.
func (tb table) order(t *testing.T, c planCase) homeplan.Order {
	t.Helper()
	home := tb.Homes[c.Home]
	order := homeplan.Order{
		Operation: c.Operation, Key: home.Key,
		Home:   hookown.Home{Harness: home.Harness, Directory: home.Directory, ThirdParty: home.ThirdParty},
		File:   tb.at(c).File(home.Directory, homeplan.FileName(home.Harness)),
		Reason: c.Reason, ShellReason: c.ShellReason,
		OlderGuards: c.OlderGuards, Everything: c.Everything,
	}
	if c.Release != "" {
		order.Release = switchjournal.Release{Path: c.Release, ID: path.Base(path.Dir(c.Release)), SHA256: strings.Repeat("a", 64)}
	}
	order.Rendered, _ = tb.registration(t, c.Rendered)
	order.Scripts, order.HasScripts = tb.registration(t, c.Scripts)
	return order
}

func (tb table) seen(t *testing.T, c planCase) switchjournal.Seen {
	t.Helper()
	seen := switchjournal.Seen{Target: c.Target}
	if string(c.File) != "null" {
		seen.File = tb.file(t, c.File).Bytes()
	}
	if c.Target != "" {
		seen.Link = switchjournal.Symlink
	}
	if c.Marked {
		seen.Mark = switchjournal.RegularFile
	}
	return seen
}

// carryOut runs a switch on a home that only this test has, where every step
// works.
func carryOut(t *testing.T, seen switchjournal.Seen, s switchjournal.Switch) (switchjournal.Result, switchjournal.Seen, []switchjournal.Step) {
	t.Helper()
	var steps []switchjournal.Step
	for range 40 {
		var step switchjournal.Step
		step, s = s.Next(seen)
		switch step.Do {
		case switchjournal.Finish:
			result, _ := s.Over()
			return result, seen, steps
		case switchjournal.Write:
			seen.Journal = true
		case switchjournal.Remove:
			seen.Journal = false
		case switchjournal.SwitchLink, switchjournal.PutLinkBack:
			seen.Link, seen.Target = switchjournal.Symlink, step.Target
		case switchjournal.WriteFile:
			seen.File = step.File
		case switchjournal.SetMark:
			seen.Mark = switchjournal.Nothing
			if step.Marked {
				seen.Mark = switchjournal.RegularFile
			}
		}
		steps = append(steps, step)
	}
	t.Fatalf("no end: %v", steps)
	return switchjournal.Result{}, seen, nil
}

// Every plan of the shared table is carried out to what it says.
func TestADecisionIsCarriedOutAsPlanned(t *testing.T) {
	tb := readTable(t, planCases)
	for _, c := range tb.Cases {
		t.Run(c.Home+"/"+c.Name, func(t *testing.T) {
			before := tb.seen(t, c)
			decided := tb.order(t, c).Decide(before, tb.at(c))
			if decided.Action != c.Want.Action || decided.Reason != c.Want.Reason {
				t.Fatalf("decided %q (%s), want %q (%s)", decided.Action, decided.Reason, c.Want.Action, c.Want.Reason)
			}
			how, after, steps := carryOut(t, before, decided.Switch)
			result := decided.Result(how)
			if result.Key != tb.Homes[c.Home].Key || result.Action != c.Want.Action || result.Reason != c.Want.Reason {
				t.Errorf("%+v", result)
			}
			if c.Want.Action == homeplan.Stop {
				if how.Status != switchjournal.Stopped || len(steps) != 0 || !decided.Changes {
					t.Errorf("a stop did %v, ended %+v, and says changes %v", steps, how, decided.Changes)
				}
				return
			}
			if how.Status != switchjournal.Committed || after.Journal {
				t.Fatalf("%+v after %v", how, steps)
			}
			if decided.Changes != (len(steps) > 0) {
				t.Errorf("changes %v, and the steps %v", decided.Changes, steps)
			}
			if after.Target != c.Want.Target || (after.Mark != switchjournal.Nothing) != c.Want.Marked {
				t.Errorf("link %q, mark %q, want %q, %v", after.Target, after.Mark, c.Want.Target, c.Want.Marked)
			}
			if string(c.Want.File) == "null" {
				if string(after.File) != string(before.File) {
					t.Errorf("a file that has to stay became\n%s", after.File)
				}
			} else if file, err := registrationfile.Parse(after.File); err != nil || !file.Equal(tb.file(t, c.Want.File)) {
				t.Errorf("file\n%s\n%v", after.File, err)
			}
			// More than one part changes only with a journal, and a journal
			// is there from the first step to the last.
			journaled := len(steps) > 0 && steps[0].Do == switchjournal.Write
			if !journaled && len(steps) > 1 {
				t.Errorf("no journal for %v", steps)
			}
			checks := slices.ContainsFunc(steps, func(s switchjournal.Step) bool { return s.Do == switchjournal.SelfTest })
			if gives := c.Want.Action == homeplan.Register || c.Want.Action == homeplan.Installed; checks != gives {
				t.Errorf("runs the release: %v, wires the home: %v", checks, gives)
			}
		})
	}
}

func TestAHomeThatCannotBeReadStopsAlone(t *testing.T) {
	order := homeplan.Order{Operation: homeplan.Sync, Key: "codex", File: "/h/.codex/hooks.json"}
	for name, c := range map[string]struct {
		seen switchjournal.Seen
		want string
	}{
		"a file for the link":   {switchjournal.Seen{Link: switchjournal.RegularFile}, "/d/dotfiles/agent-hooks/current/codex/agent-hook is not a symlink"},
		"a file that is broken": {switchjournal.Seen{File: []byte("[]")}, "/h/.codex/hooks.json: must be a JSON object"},
	} {
		decided := order.Decide(c.seen, place)
		want := "cannot read the home's state: " + c.want
		if decided.Action != homeplan.Stop || decided.Reason != want || !decided.Changes {
			t.Errorf("%s: %+v", name, decided)
		}
		how, _, steps := carryOut(t, c.seen, decided.Switch)
		if got := decided.Result(how).Message(); len(steps) != 0 || got != "agent-hook: codex stopped: "+want {
			t.Errorf("%s: %q after %v", name, got, steps)
		}
	}
}

func TestARenderIsAskedForInTheHomesForm(t *testing.T) {
	for _, c := range []struct {
		harness hookown.Harness
		at      switchjournal.Place
		want    string
	}{
		{hookown.Claude, place, "--harness claude --os linux --binary /d/dotfiles/agent-hooks/current/x/agent-hook"},
		{hookown.Codex, place, "--harness codex --os linux --binary /d/dotfiles/agent-hooks/current/x/agent-hook --shell sh"},
		{hookown.Claude, windows, `--harness claude --os windows --binary C:\d\current\x\agent-hook.exe`},
		{hookown.Codex, windows, `--harness codex --os windows --binary C:\d\current\x\agent-hook.exe --shell powershell`},
	} {
		order := homeplan.Order{Key: "x", Home: hookown.Home{Harness: c.harness}}
		if got := strings.Join(order.Render(c.at), " "); got != c.want {
			t.Errorf("%s\nwant %s", got, c.want)
		}
	}
}

func TestOnlyAUsableRenderOffersTheRelease(t *testing.T) {
	tb := readTable(t, planCases)
	home := tb.Homes["claude"]
	order := homeplan.Order{Key: "claude", Home: hookown.Home{Harness: home.Harness, Directory: home.Directory}, Reason: "none yet"}
	release := switchjournal.Release{Path: "/r/1111111111111111/agent-hook", ID: "1111111111111111", SHA256: "aa"}
	render := func(name string) homeplan.Rendered {
		hooks, _ := tb.registration(t, name)
		return homeplan.Rendered{Text: registrationfile.File{}.WithHooks(hooks).Bytes()}
	}

	offered := order.Offered(release, render("claude render"))
	if offered.Release != release || offered.Reason != "none yet" || len(offered.Rendered) == 0 {
		t.Errorf("%+v", offered)
	}
	for want, rendered := range map[string]homeplan.Rendered{
		"render: must be a JSON object":                           {Text: []byte("[]")},
		"render: render did not provide hook blocks":              {Text: []byte("{}")},
		"render: render contains handlers not owned by this home": render("claude scripts"),
		"render: exit status 1: no such hook":                     {Exit: 1, Text: render("claude render").Text, Problem: " no such hook\n"},
	} {
		// Also when an earlier render was usable.
		got := offered.Offered(release, rendered)
		if got.Release != (switchjournal.Release{}) || got.Rendered != nil || got.Reason != want {
			t.Errorf("%s: %+v, want %s", rendered.Text, got, want)
		}
	}
}

func TestAnOrderTakesTheScriptsThatThereAre(t *testing.T) {
	const group = `[{"hooks":[{"type":"command","command":"bash x"}]}]`
	for _, c := range []struct {
		raw    []byte
		has    bool
		events int
	}{
		{nil, false, 0},
		{[]byte("null"), false, 0},
		{[]byte("{}"), true, 0},
		{[]byte(`{"PreToolUse":` + group + `}`), true, 1},
	} {
		order, err := homeplan.Order{Key: "claude"}.WithScripts(c.raw)
		if err != nil || order.Key != "claude" || order.HasScripts != c.has || len(order.Scripts) != c.events {
			t.Errorf("%s: %+v, %v", c.raw, order, err)
		}
	}
	if order, err := (homeplan.Order{}).WithScripts([]byte("[]")); err == nil || !strings.HasPrefix(err.Error(), "scripts: ") || order.HasScripts {
		t.Errorf("%+v, %v", order, err)
	}
}

// A home that has no registration, and no scripts to register, gets none.
func TestAHomeWithoutARegistrationKeepsNone(t *testing.T) {
	for _, c := range []struct {
		operation homeplan.Operation
		want      switchjournal.Do
		marked    bool
	}{
		{homeplan.Uninstall, switchjournal.SetMark, true},
		{homeplan.Sync, switchjournal.Finish, false},
	} {
		order := homeplan.Order{Operation: c.operation, Key: "claude", Home: hookown.Home{Harness: hookown.Claude, Directory: "/h/.claude"}, Reason: "no Go"}
		change := order.Decide(switchjournal.Seen{}, switchjournal.Place{OS: "linux"}).Switch
		if step, _ := change.Next(switchjournal.Seen{}); step.Do != c.want || step.Marked != c.marked {
			t.Errorf("%s: %+v", c.operation, step)
		}
	}
}

func TestOnlyCodexIsAskedForItsShell(t *testing.T) {
	for _, c := range []struct {
		harness   hookown.Harness
		operation homeplan.Operation
		want      bool
	}{
		{hookown.Codex, homeplan.Sync, true},
		{hookown.Codex, homeplan.Install, true},
		{hookown.Codex, homeplan.Uninstall, false},
		{hookown.Claude, homeplan.Sync, false},
	} {
		order := homeplan.Order{Operation: c.operation, Home: hookown.Home{Harness: c.harness}}
		if order.AsksShell() != c.want {
			t.Errorf("%s, %s: want %v", c.harness, c.operation, c.want)
		}
	}
	if homeplan.FileName(hookown.Codex) != "hooks.json" || homeplan.FileName(hookown.Claude) != "settings.json" {
		t.Error("the registration files' names")
	}
}

func TestTheLineOfAResult(t *testing.T) {
	for _, c := range []struct {
		result homeplan.Result
		want   string
	}{
		{homeplan.Result{Action: homeplan.Register, Status: switchjournal.Committed, ReleaseID: "11"}, "wired (11)"},
		{homeplan.Result{Action: homeplan.Installed, Status: switchjournal.Committed, ReleaseID: "11"}, "wired (11)"},
		{homeplan.Result{Action: homeplan.Link, Status: switchjournal.Committed, ReleaseID: "11"}, "link moved to 11"},
		{homeplan.Result{Action: homeplan.Nothing, Status: switchjournal.Committed, ReleaseID: "11"}, "unchanged"},
		{homeplan.Result{Action: homeplan.Keep, Status: switchjournal.Committed, Reason: "no Go"}, "kept: no Go"},
		{homeplan.Result{Action: homeplan.Scripts, Status: switchjournal.Committed, Reason: "no Go"}, "scripts: no Go"},
		{homeplan.Result{Action: homeplan.Unregister, Status: switchjournal.Committed}, "uninstalled"},
		{homeplan.Result{Action: homeplan.Uninstalled, Status: switchjournal.Committed}, "uninstalled"},
		{homeplan.Result{Action: homeplan.Stop, Status: switchjournal.Stopped, Reason: "no F"}, "stopped: no F"},
		{homeplan.Result{Action: homeplan.Register, Status: switchjournal.Stopped, Reason: "odd link"}, "stopped: odd link"},
		{homeplan.NotAsked("work-a"), "stopped: this run was not asked about it"},
		{homeplan.Result{Action: homeplan.Register, Status: switchjournal.Restored, Reason: "selftest"}, "restored: selftest; its registration is as it was"},
		{homeplan.Result{Action: homeplan.Register, Status: switchjournal.Abandoned, Reason: "an edit"}, "stopped: an edit; nothing of the change remains; run sync again"},
	} {
		c.result.Key = "work-a"
		if got := c.result.Message(); got != "agent-hook: work-a "+c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
}

func TestWhatEachCommandDoes(t *testing.T) {
	type does struct {
		plans             homeplan.Operation
		release           homeplan.ReleaseSource
		changes, collects bool
		refusal           string
	}
	for command, want := range map[string]does{
		"sync":      {homeplan.Sync, homeplan.Publish, true, false, ""},
		"install":   {homeplan.Install, homeplan.Publish, true, false, "no release: no Go"},
		"uninstall": {homeplan.Uninstall, homeplan.NoRelease, true, false, ""},
		"preview":   {homeplan.Sync, homeplan.LookUp, false, false, ""},
		"gc":        {"", homeplan.NoRelease, true, true, ""},
	} {
		run, err := homeplan.RunOf(command)
		if got := (does{run.Plans, run.Release, run.Changes, run.Collects, run.Refusal("no Go")}); err != nil || got != want {
			t.Errorf("%s: %+v, %v, want %+v", command, got, err, want)
		}
		if run.Applies() != (command == "sync" || command == "install" || command == "uninstall") {
			t.Errorf("%s applies: %v", command, run.Applies())
		}
		if run.Refusal("") != "" {
			t.Errorf("%s is refused with a release", command)
		}
	}
	if _, err := homeplan.RunOf("switch"); err == nil || err.Error() != "unknown operation: switch" {
		t.Errorf("an unknown command: %v", err)
	}
}

func TestTheLinesOfARecovery(t *testing.T) {
	for _, c := range []struct {
		how        switchjournal.Result
		line, stop string
	}{
		{switchjournal.Result{Status: switchjournal.Committed}, "agent-hook: codex recovered: committed", ""},
		{switchjournal.Result{Status: switchjournal.Restored, Reason: "cut"}, "agent-hook: codex recovered: restored (cut)", ""},
		{switchjournal.Result{Status: switchjournal.Stopped, Reason: "odd"}, "agent-hook: codex recovered: stopped (odd)", "recovery stopped in codex: odd"},
	} {
		if got := homeplan.Recovered("codex", c.how); got != c.line {
			t.Errorf("%q, want %q", got, c.line)
		}
		if got := homeplan.RecoveryStop("codex", c.how); got != c.stop {
			t.Errorf("%q, want %q", got, c.stop)
		}
	}
}
