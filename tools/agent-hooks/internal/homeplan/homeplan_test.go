package homeplan_test

import (
	_ "embed"
	"slices"
	"testing"

	"github.com/goccy/go-json/jsontext"
	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/homeplan"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/hookown"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
)

//go:embed testdata/plan-cases.json
var planCases []byte

// table is testdata/plan-cases.json, which sync's own plan
// (tests/unit/test_agent_hook_cases.py) reads too, so both keep one rule.
type table struct {
	About string `json:"about"`
	Homes map[string]struct {
		Key        string          `json:"key"`
		Harness    hookown.Harness `json:"harness"`
		Directory  string          `json:"directory"`
		ThirdParty []string        `json:"third_party"`
	} `json:"homes"`
	Groups        map[string]jsontext.Value `json:"groups"`
	Registrations map[string]jsontext.Value `json:"registrations"`
	Cases         []planCase                `json:"cases"`
}

type planCase struct {
	Name        string             `json:"name"`
	Home        string             `json:"home"`
	Operation   homeplan.Operation `json:"operation"`
	File        jsontext.Value     `json:"file"`
	Target      string             `json:"target"`
	Marked      bool               `json:"marked"`
	Release     string             `json:"release"`
	Rendered    string             `json:"rendered"`
	Scripts     string             `json:"scripts"`
	Reason      string             `json:"reason"`
	ShellReason string             `json:"shell_reason"`
	OlderGuards bool               `json:"older_guards"`
	Everything  bool               `json:"everything"`
	Want        struct {
		Action homeplan.Action `json:"action"`
		Reason string          `json:"reason"`
		File   jsontext.Value  `json:"file"`
		Target string          `json:"target"`
		Marked bool            `json:"marked"`
	} `json:"want"`
}

func readTable(t *testing.T, data []byte) table {
	t.Helper()
	var read table
	if err := json.Unmarshal(data, &read, json.RejectUnknownMembers(true)); err != nil || len(read.Cases) == 0 {
		t.Fatalf("plan cases: %v", err)
	}
	return read
}

// file reads a registration file whose groups are written by name.
func (tb table) file(t *testing.T, text jsontext.Value) registrationfile.File {
	t.Helper()
	if text == nil || string(text) == "null" {
		return registrationfile.File{}
	}
	var members map[string]jsontext.Value
	if err := json.Unmarshal(text, &members); err != nil {
		t.Fatal(err)
	}
	if hooks, ok := members["hooks"]; ok {
		var events map[string][]jsontext.Value
		if err := json.Unmarshal(hooks, &events); err != nil {
			t.Fatal(err)
		}
		for _, groups := range events {
			for i, group := range groups {
				var name string
				if json.Unmarshal(group, &name) == nil {
					if groups[i], ok = tb.Groups[name]; !ok {
						t.Fatalf("no group %q", name)
					}
				}
			}
		}
		members["hooks"] = marshal(t, events)
	}
	file, err := registrationfile.Parse(marshal(t, members))
	if err != nil {
		t.Fatal(err)
	}
	return file
}

func (tb table) registration(t *testing.T, name string) (registrationfile.Hooks, bool) {
	t.Helper()
	if name == "" {
		return nil, false
	}
	return tb.file(t, slices.Concat(jsontext.Value(`{"hooks":`), tb.Registrations[name], jsontext.Value("}"))).Hooks(), true
}

func marshal(t *testing.T, value any) []byte {
	t.Helper()
	text, err := json.Marshal(value, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return text
}

func (tb table) check(t *testing.T, c planCase) {
	t.Helper()
	home := tb.Homes[c.Home]
	facts := homeplan.Facts{
		Operation: c.Operation, Key: home.Key,
		Home:   hookown.Home{Harness: home.Harness, Directory: home.Directory, ThirdParty: home.ThirdParty},
		File:   tb.file(t, c.File),
		Absent: string(c.File) == "null", Target: c.Target, Marked: c.Marked,
		Release: c.Release, Reason: c.Reason, ShellReason: c.ShellReason,
		OlderGuards: c.OlderGuards, Everything: c.Everything,
	}
	facts.Rendered, _ = tb.registration(t, c.Rendered)
	facts.Scripts, facts.HasScripts = tb.registration(t, c.Scripts)

	plan := homeplan.Of(facts)

	if plan.Action != c.Want.Action || plan.Reason != c.Want.Reason {
		t.Errorf("plan %q (%s), want %q (%s)", plan.Action, plan.Reason, c.Want.Action, c.Want.Reason)
	}
	if plan.Target != c.Want.Target || plan.Marked != c.Want.Marked {
		t.Errorf("target %q, marked %v, want %q, %v", plan.Target, plan.Marked, c.Want.Target, c.Want.Marked)
	}
	writes := string(c.Want.File) != "null"
	if plan.Writes != writes {
		t.Fatalf("writes %v, want %v", plan.Writes, writes)
	}
	if want := tb.file(t, c.Want.File); writes && !plan.File.Equal(want) {
		t.Errorf("file\n%s\nwant\n%s", plan.File.Bytes(), want.Bytes())
	}
	if got, want := plan.Changes(facts), writes || c.Target != c.Want.Target || c.Marked != c.Want.Marked; got != want {
		t.Errorf("changes %v, want %v", got, want)
	}
}

func TestAPlanFollowsTheSharedCases(t *testing.T) {
	tb := readTable(t, planCases)
	for _, c := range tb.Cases {
		t.Run(c.Home+"/"+c.Name, func(t *testing.T) { tb.check(t, c) })
	}
}

// A sync that ran leaves nothing for the next one to do.
func TestAPlanIsDoneOnce(t *testing.T) {
	tb := readTable(t, planCases)
	for _, c := range tb.Cases {
		if c.Want.Action == homeplan.Stop {
			continue
		}
		t.Run(c.Home+"/"+c.Name, func(t *testing.T) {
			if string(c.Want.File) != "null" {
				c.File = c.Want.File
			}
			home := tb.Homes[c.Home]
			facts := homeplan.Facts{
				Operation: homeplan.Sync, Key: home.Key,
				Home: hookown.Home{Harness: home.Harness, Directory: home.Directory},
				File: tb.file(t, c.File), Absent: string(c.File) == "null",
				Target: c.Want.Target, Marked: c.Want.Marked,
				Release: c.Release, Reason: c.Reason, ShellReason: c.ShellReason,
				OlderGuards: c.OlderGuards, Everything: c.Everything,
			}
			facts.Rendered, _ = tb.registration(t, c.Rendered)
			facts.Scripts, facts.HasScripts = tb.registration(t, c.Scripts)
			first := homeplan.Of(facts)
			facts.Target, facts.Marked = first.Target, first.Marked
			if first.Writes {
				facts.File, facts.Absent = first.File, false
			}
			if second := homeplan.Of(facts); second.Changes(facts) {
				t.Errorf("after %q, a sync does %q again", first.Action, second.Action)
			}
		})
	}
}

func TestARenderIsRefusedUnlessEveryGroupIsAgentHooks(t *testing.T) {
	tb := readTable(t, planCases)
	home := func(name string) hookown.Home {
		return hookown.Home{Harness: tb.Homes[name].Harness, Directory: tb.Homes[name].Directory}
	}
	for name, c := range map[string]struct{ home, hooks, want string }{
		"claude's render":            {"claude", "claude render", ""},
		"codex's render":             {"codex", "codex render", ""},
		"the render of another home": {"claude", "codex render", "render contains handlers not owned by this home"},
		"scripts":                    {"codex", "codex scripts", "render contains handlers not owned by this home"},
		"nothing":                    {"claude", "no scripts at all", "render did not provide hook blocks"},
	} {
		hooks, _ := tb.registration(t, c.hooks)
		if got := homeplan.RenderProblem(home(c.home), hooks); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	// One group that is not agent-hook's is enough.
	render, _ := tb.registration(t, "claude render")
	scripts, _ := tb.registration(t, "claude scripts")
	if homeplan.RenderProblem(home("claude"), render.With("Stop", scripts.Of("PostToolUse"))) == "" {
		t.Error("a render with a script passed")
	}
}
