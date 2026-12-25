package registrationfile_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
)

func parse(t *testing.T, raw string) registrationfile.File {
	t.Helper()
	file, err := registrationfile.Parse([]byte(raw))
	if err != nil {
		t.Fatalf("Parse(%s): %v", raw, err)
	}
	return file
}

const oneGroup = `{"matcher":"Bash","hooks":[{"type":"command","command":"a","args":["x"],"timeout":30}]}`

func TestAMissingFileIsAnEmptyObject(t *testing.T) {
	file, err := registrationfile.Parse(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(file.Hooks()) != 0 || string(file.Bytes()) != "{}\n" {
		t.Errorf("hooks %v, text %q; want none, and an empty object", file.Hooks(), file.Bytes())
	}
}

func TestAGroupIsReadAsItsHarnessReadsIt(t *testing.T) {
	file := parse(t, `{"hooks":{"PreToolUse":[`+oneGroup+`,{"hooks":[{"command":"b","async":true}]},{"matcher":null}],"Stop":[]}}`)
	hooks := file.Hooks()
	if len(hooks) != 2 || hooks[0].Name != "PreToolUse" || hooks[1].Name != "Stop" || len(hooks[1].Groups) != 0 {
		t.Fatalf("events: %+v", hooks)
	}
	groups := hooks.Of("PreToolUse")
	if len(groups) != 3 {
		t.Fatalf("groups: %+v", groups)
	}
	first := groups[0].Handlers[0]
	if groups[0].Matcher != `"Bash"` || first.Type != "command" || first.Command != "a" || !first.HasArgs ||
		strings.Join(first.Args, ",") != "x" || strings.Join(first.Members, ",") != "type,command,args,timeout" {
		t.Errorf("the first group: %+v", groups[0])
	}
	second := groups[1].Handlers[0]
	if second.Type != "" || second.HasArgs || strings.Join(second.Members, ",") != "command,async" {
		t.Errorf("a handler with no type and no args: %+v", second)
	}
	// A matcher that is not there and one that is null match the same calls.
	if groups[1].Matcher != "null" || groups[2].Matcher != "null" || len(groups[2].Handlers) != 0 {
		t.Errorf("no matcher: %q and %q, handlers %v", groups[1].Matcher, groups[2].Matcher, groups[2].Handlers)
	}
	if hooks.Of("Other") != nil {
		t.Error("an event that is not there has groups")
	}
}

func TestAFileThatCannotBeReadSafelyIsRefused(t *testing.T) {
	for name, test := range map[string]struct{ raw, reason string }{
		"an empty file":                 {"", "JSON"},
		"not JSON":                      {"{,}", "JSON"},
		"a comment":                     {"{} // x", "JSON"},
		"two values":                    {"{} {}", "JSON"},
		"an array":                      {"[]", "JSON object"},
		"null":                          {"null", "JSON object"},
		"a member twice":                {`{"env":{},"env":{"A":"1"}}`, "duplicate"},
		"a member twice, deep below":    {`{"env":{"A":[{"b":1,"b":2}]}}`, "duplicate"},
		"bytes that are no UTF-8":       {"{\"a\":\"\xff\"}", "UTF-8"},
		"half of a surrogate pair":      {`{"a":"\ud800"}`, "JSON"},
		"hooks that are a list":         {`{"hooks":[]}`, "hooks must be an object"},
		"hooks that are null":           {`{"hooks":null}`, "hooks must be an object"},
		"an event that is no list":      {`{"hooks":{"Stop":{}}}`, "hooks.Stop must be a list of objects"},
		"a group that is no object":     {`{"hooks":{"Stop":["x"]}}`, "hooks.Stop must be a list of objects"},
		"handlers that are no list":     {`{"hooks":{"Stop":[{"hooks":{}}]}}`, "each block of hooks.Stop must hold a list of objects"},
		"handlers that are null":        {`{"hooks":{"Stop":[{"hooks":null}]}}`, "each block of hooks.Stop must hold a list of objects"},
		"a handler that is no object":   {`{"hooks":{"Stop":[{"hooks":[1]}]}}`, "each block of hooks.Stop must hold a list of objects"},
		"a command that is no string":   {`{"hooks":{"Stop":[{"hooks":[{"command":1}]}]}}`, "a command in hooks.Stop must be a string"},
		"args that are no list":         {`{"hooks":{"Stop":[{"hooks":[{"args":"x"}]}]}}`, "args in hooks.Stop must be a list of strings"},
		"args with a number among them": {`{"hooks":{"Stop":[{"hooks":[{"args":["x",1]}]}]}}`, "args in hooks.Stop must be a list of strings"},
	} {
		raw := []byte(test.raw)
		_, err := registrationfile.Parse(raw)
		if err == nil || !strings.Contains(err.Error(), test.reason) {
			t.Errorf("%s: %v, want a refusal with %q", name, err, test.reason)
		}
	}
}

func TestReplacingTheHooksKeepsEveryOtherMemberInItsPlace(t *testing.T) {
	file := parse(t, `{"z":1.0,"hooks":{"Stop":[{"hooks":[]}]},"a":"é/\u00e9","n":12345678901234567890}`)
	other := parse(t, `{"hooks":{"PreToolUse":[`+oneGroup+`]}}`).Hooks()
	want := `{
  "z": 1.0,
  "hooks": {
    "PreToolUse": [
      {
        "matcher": "Bash",
        "hooks": [
          {
            "type": "command",
            "command": "a",
            "args": [
              "x"
            ],
            "timeout": 30
          }
        ]
      }
    ]
  },
  "a": "é/\u00e9",
  "n": 12345678901234567890
}
`
	if got := string(file.WithHooks(other).Bytes()); got != want {
		t.Errorf("got %s\nwant %s", got, want)
	}
	if got := string(file.Bytes()); !strings.Contains(got, `"Stop"`) {
		t.Errorf("the file itself changed: %s", got)
	}
}

func TestHooksGoToTheEndOfAFileThatHasNone(t *testing.T) {
	hooks := parse(t, `{"hooks":{"Stop":[{}]}}`).Hooks()
	if got := string(parse(t, `{"a":1}`).WithHooks(hooks).Bytes()); got != "{\n  \"a\": 1,\n  \"hooks\": {\n    \"Stop\": [\n      {}\n    ]\n  }\n}\n" {
		t.Errorf("got %s", got)
	}
}

func TestNoHooksAtAllRemovesTheMember(t *testing.T) {
	file := parse(t, `{"a":1,"hooks":{"Stop":[]},"b":2}`)
	if got := string(file.WithHooks(nil).Bytes()); got != "{\n  \"a\": 1,\n  \"b\": 2\n}\n" {
		t.Errorf("got %s", got)
	}
	if got := string(parse(t, `{"a":1}`).WithHooks(nil).Bytes()); got != "{\n  \"a\": 1\n}\n" {
		t.Errorf("a file with no hooks changed: %s", got)
	}
}

func TestTheHooksOfAnotherFileComeAsTheyAreThere(t *testing.T) {
	for _, c := range []struct{ name, file, other, want string }{
		{"in the place of the old ones", `{"hooks":{"Stop":[{}]},"b":2}`, `{"a":1,"hooks":{"Pre":[]}}`, `{"hooks":{"Pre":[]},"b":2}`},
		{"last when there were none", `{"b":2}`, `{"hooks":{"Pre":[]},"a":1}`, `{"b":2,"hooks":{"Pre":[]}}`},
		{"empty", `{"b":2,"hooks":{"Stop":[{}]}}`, `{"hooks":{}}`, `{"b":2,"hooks":{}}`},
		{"none", `{"hooks":{"Stop":[{}]},"b":2}`, `{"a":1}`, `{"b":2}`},
		{"none, and none before", `{"b":2}`, `{}`, `{"b":2}`},
	} {
		other := parse(t, c.other)
		got := parse(t, c.file).WithHooksOf(other)
		if string(got.Bytes()) != string(parse(t, c.want).Bytes()) {
			t.Errorf("%s: %s", c.name, got.Bytes())
		}
		if !got.SameHooks(other) || !got.Hooks().Equal(other.Hooks()) {
			t.Errorf("%s: the hooks are not the other file's", c.name)
		}
	}
}

func TestTwoFilesAreTheSameByMeaning(t *testing.T) {
	for _, test := range []struct {
		name, a, b  string
		same, hooks bool
	}{
		{"the order of members and the form of a number", `{"a":1,"hooks":{"X":[{"t":30}],"Y":[]}}`, `{"hooks":{"Y":[],"X":[{"t":3e1}]},"a":1.0}`, true, true},
		{"an escape", `{"a":"é"}`, `{"a":"\u00e9"}`, true, true},
		{"another member", `{"a":1,"hooks":{}}`, `{"a":2,"hooks":{}}`, false, true},
		{"the order of groups", `{"hooks":{"X":[{"t":1},{"t":2}]}}`, `{"hooks":{"X":[{"t":2},{"t":1}]}}`, false, false},
		{"no hooks and empty hooks", `{}`, `{"hooks":{}}`, false, false},
		{"integers that a double cannot tell apart", `{"a":9007199254740993}`, `{"a":9007199254740992}`, false, true},
	} {
		a, b := parse(t, test.a), parse(t, test.b)
		if a.Equal(b) != test.same || b.Equal(a) != test.same {
			t.Errorf("%s: Equal is not %v", test.name, test.same)
		}
		if a.SameHooks(b) != test.hooks || b.SameHooks(a) != test.hooks {
			t.Errorf("%s: SameHooks is not %v", test.name, test.hooks)
		}
	}
}

func TestHooksAreTheSameWithTheirEventsInAnyOrder(t *testing.T) {
	hooks := func(raw string) registrationfile.Hooks { return parse(t, `{"hooks":`+raw+`}`).Hooks() }
	one := hooks(`{"X":[{"t":1}],"Y":[{"t":2}]}`)
	for raw, want := range map[string]bool{
		`{"Y":[{"t":2}],"X":[{"t":1}]}`:             true,
		`{"X":[{"t":1}]}`:                           false,
		`{"X":[{"t":1}],"Y":[{"t":2}],"Z":[{}]}`:    false,
		`{"X":[{"t":1}],"Y":[{"t":3}]}`:             false,
		`{"X":[{"t":1}],"Y":[{"t":2},{"t":2}]}`:     false,
		`{"X":[{"t":1}],"Z":[{"t":2}]}`:             false,
		`{"X":[{"t":1}],"Y":[{"t":2,"matcher":1}]}`: false,
	} {
		if got := one.Equal(hooks(raw)); got != want {
			t.Errorf("Equal(%s) = %v", raw, got)
		}
	}
}

func TestAnEmptiedGroupKeepsEverythingButItsHandlers(t *testing.T) {
	group := parse(t, `{"hooks":{"X":[{"hooks":[{"command":"a"}],"matcher":"Bash","note":{"k":[1]}}]}}`).Hooks().Of("X")[0]
	empty := group.Emptied()
	want := parse(t, `{"hooks":{"X":[{"matcher":"Bash","note":{"k":[1]},"hooks":[]}]}}`).Hooks().Of("X")[0]
	if !empty.Equal(want) || len(empty.Handlers) != 0 || empty.Matcher != group.Matcher {
		t.Errorf("got %+v, want %+v", empty, want)
	}
	if len(group.Handlers) != 1 || group.Equal(empty) {
		t.Error("the group itself changed")
	}
	written := registrationfile.Hooks{{Name: "X", Groups: []registrationfile.Group{empty}}}
	if got := string(parse(t, `{}`).WithHooks(written).Bytes()); !strings.Contains(got, `"hooks": []`) || strings.Contains(got, "command") {
		t.Errorf("written as %s", got)
	}
}

func TestWithReplacesOneEventAndKeepsTheOrder(t *testing.T) {
	hooks := parse(t, `{"hooks":{"X":[{"t":1}],"Y":[{"t":2}]}}`).Hooks()
	group := hooks.Of("Y")
	got := hooks.With("X", group).With("Z", group)
	if len(got) != 3 || got[0].Name != "X" || got[1].Name != "Y" || got[2].Name != "Z" || !got[0].Groups[0].Equal(group[0]) {
		t.Errorf("got %+v", got)
	}
	if hooks.Of("X")[0].Equal(group[0]) || len(hooks) != 2 {
		t.Error("the hooks themselves changed")
	}
	if got := got.Without("Y"); len(got) != 2 || got[0].Name != "X" || got[1].Name != "Z" {
		t.Errorf("Without: %+v", got)
	}
}

func TestTheHooksAloneReadAsInTheirFile(t *testing.T) {
	hooks, err := registrationfile.ParseHooks([]byte(`{"PreToolUse":[` + oneGroup + `]}`))
	if want := parse(t, `{"hooks":{"PreToolUse":[`+oneGroup+`]}}`).Hooks(); err != nil || !hooks.Equal(want) {
		t.Errorf("%+v, %v", hooks, err)
	}
	for _, raw := range []string{"", "[]", "null", `{"a":[],"a":[]}`, `{"a":{}}`, `{}{}`} {
		if hooks, err := registrationfile.ParseHooks([]byte(raw)); err == nil {
			t.Errorf("%s reads as %+v", raw, hooks)
		}
	}
}
