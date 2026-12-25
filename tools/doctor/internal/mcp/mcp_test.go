package mcp_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/mcp"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
)

const declaration = `{
	"servers": {
		"docs": {"url": "https://docs.example/mcp"},
		"plugged": {"url": "https://plugged.example/mcp", "claude_plugin": "plugged@m"},
		"private": {"url": "https://private.example/mcp", "sign_in": true}
	},
	"guided": {
		"keyed": {"url": "https://keyed.example/mcp", "header": "X-Key", "env": "KEYED_KEY", "setup": "https://keyed.example/setup", "steps": ["make a key"]}
	}
}`

func parse(t *testing.T, text string) mcp.Declared {
	t.Helper()
	declared, err := mcp.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	return declared
}

func wantTexts(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s =\n  %s\nwant\n  %s", what, strings.Join(got, "\n  "), strings.Join(want, "\n  "))
	}
}

// wantSteps compares steps written as `why: command; command`.
func wantSteps(t *testing.T, what string, steps []reconcile.Step, want ...string) {
	t.Helper()
	var got []string
	for _, step := range steps {
		var commands []string
		for _, command := range step.Commands {
			commands = append(commands, strings.Join(command, " "))
		}
		got = append(got, step.Why+": "+strings.Join(commands, "; "))
	}
	wantTexts(t, what, got, want...)
}

func TestADeclarationNobodyCanUseIsRefused(t *testing.T) {
	edit := func(old, text string) string {
		if !strings.Contains(declaration, old) {
			t.Fatalf("the declaration has no %q", old)
		}
		return strings.Replace(declaration, old, text, 1)
	}
	for name, text := range map[string]string{
		"no file":          "",
		"no servers":       `{"guided": {}}`,
		"a plain http URL": edit("https://docs", "http://docs"),
		"a misspelled key": edit(`"sign_in"`, `"signin"`),
		"a guided URL":     edit("https://keyed.example/mcp", "keyed"),
		"no header":        edit("X-Key", ""),
		"no env":           edit("KEYED_KEY", ""),
		"no setup":         edit("https://keyed.example/setup", ""),
	} {
		if declared, err := mcp.Parse([]byte(text)); err == nil {
			t.Errorf("%s was read as %+v", name, declared)
		}
	}
}

func TestEachAgentGetsTheServersThroughItsOwnCommand(t *testing.T) {
	declared := parse(t, declaration)
	empty := mcp.Registry{}
	wantSteps(t, "claude", declared.Steps(mcp.Claude, empty),
		"docs is missing: claude mcp add --scope user --transport http docs https://docs.example/mcp",
		"private is missing: claude mcp add --scope user --transport http private https://private.example/mcp")
	wantSteps(t, "codex", declared.Steps(mcp.Codex, empty),
		"docs is missing: codex mcp add docs --url https://docs.example/mcp",
		"plugged is missing: codex mcp add plugged --url https://plugged.example/mcp")
	wantSteps(t, "pi", declared.Steps(mcp.Pi, empty),
		"docs is missing: pi mcp add docs --url https://docs.example/mcp",
		"plugged is missing: pi mcp add plugged --url https://plugged.example/mcp",
		"private is missing: pi mcp add private --url https://private.example/mcp")
	wantSteps(t, "antigravity", declared.Steps(mcp.Antigravity, mcp.Registry{"plugged": "https://plugged.example/mcp", "docs": "https://docs.example/mcp"}),
		"private is missing: antigravity mcp add private https://private.example/mcp")
}

func TestAServerAtAnotherURLIsReplacedAndAPersonsOwnIsLeftAlone(t *testing.T) {
	declared := parse(t, declaration)
	held := mcp.Registry{"docs": "https://old.example", "private": "", "mine": "https://mine.example"}
	wantSteps(t, "claude", declared.Steps(mcp.Claude, held),
		"docs is at another URL: claude mcp remove docs --scope user; claude mcp add --scope user --transport http docs https://docs.example/mcp",
		"private is at another URL: claude mcp remove private --scope user; claude mcp add --scope user --transport http private https://private.example/mcp")
	held = mcp.Registry{"docs": "https://old.example", "plugged": "https://plugged.example/mcp"}
	wantSteps(t, "codex", declared.Steps(mcp.Codex, held),
		"docs is at another URL: codex mcp remove docs; codex mcp add docs --url https://docs.example/mcp")
}

func TestARunSaysHowToSignIn(t *testing.T) {
	declared := parse(t, declaration)
	fixed := []string{"docs is missing", "private is missing"}
	wantTexts(t, "pi", declared.SignIns(mcp.Pi, fixed), "private: sign in once: pi mcp login private")
	wantTexts(t, "antigravity", declared.SignIns(mcp.Antigravity, []string{"private is at another URL"}), "private: sign in once, when Antigravity asks")
	wantTexts(t, "claude", declared.SignIns(mcp.Claude, fixed))
	wantTexts(t, "nothing new", declared.SignIns(mcp.Pi, []string{"docs is missing"}))
}

func TestWhatNeedsAPersonIsSaidForEachPlaceThatLacksIt(t *testing.T) {
	declared := parse(t, declaration)
	places := mcp.Places("/home/me", []string{".claude-work"}, nil)
	var held []mcp.Held
	for _, place := range places {
		held = append(held, mcp.Held{Place: place, Registry: mcp.Registry{}})
	}
	wantTexts(t, "nobody has it", declared.Guidance(held),
		"private for codex: codex mcp add private --url https://private.example/mcp (it signs in through the browser)",
		"keyed needs an API key, so it is set up by hand (https://keyed.example/setup), in a personal project, never one tofu manages, once:",
		"keyed setup: make a key",
		`keyed for claude ~: claude mcp add --scope user --transport http --header "X-Key: <key>" keyed https://keyed.example/mcp`,
		`keyed for claude ~/.claude-work: CLAUDE_CONFIG_DIR=~/.claude-work claude mcp add --scope user --transport http --header "X-Key: <key>" keyed https://keyed.example/mcp`,
		`keyed for codex: codex mcp add keyed --url https://keyed.example/mcp, then under [mcp_servers.keyed] in config.toml set env_http_headers = { "X-Key" = "KEYED_KEY" } and export KEYED_KEY`,
		"keyed for pi: pi mcp add keyed --url https://keyed.example/mcp --header X-Key=<key>",
		`keyed for antigravity: antigravity mcp add --header "X-Key: <key>" keyed https://keyed.example/mcp`)
	for i := range held {
		held[i].Registry = mcp.Registry{"private": "", "keyed": ""}
	}
	wantTexts(t, "everybody has it", declared.Guidance(held))
	for i := range held {
		held[i].Registry = nil
	}
	wantTexts(t, "nobody could be read", declared.Guidance(held))
	held[0].Registry = mcp.Registry{}
	wantTexts(t, "a sign-in that only Claude lacks", parse(t, `{"servers": {"private": {"url": "https://p", "sign_in": true}}}`).Guidance(held))
}

func TestAPlainClaudeAndTheOneOfAHomeGetAnEnvironmentOfTheirOwn(t *testing.T) {
	started := []string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/home/me/.claude"}
	for _, one := range []struct {
		place mcp.Place
		want  []string
	}{
		{mcp.Place{Kind: mcp.Claude}, []string{"PATH=/bin"}},
		{mcp.Place{Kind: mcp.Claude, Home: "/home/me/.claude-work"}, []string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/home/me/.claude-work"}},
		{mcp.Place{Kind: mcp.Codex}, started},
	} {
		if got := one.place.Environment(started); !slices.Equal(got, one.want) {
			t.Errorf("%+v gets %q, want %q", one.place, got, one.want)
		}
	}
}

func TestTheAgentOfAHomeRunsInThatHome(t *testing.T) {
	const user = "/home/me"
	if got := mcp.ClaudeHomes(user, []string{".claude-work"})[0].Folder(user); got != "/home/me/.claude-work" {
		t.Errorf("the claude of a home runs in %s", got)
	}
	for _, kind := range mcp.Kinds() {
		if got := (mcp.Place{Kind: kind}).Folder(user); got != user {
			t.Errorf("%s runs in %s, want the user's home", kind, got)
		}
	}
}

func TestTheRegistriesOfThisUser(t *testing.T) {
	var got []string
	for _, place := range mcp.Places("/home/me", []string{".claude", ".claude-work"}, []string{"CODEX_HOME=/codex", "PI_CODING_AGENT_DIR="}) {
		got = append(got, strings.Join([]string{place.Kind, place.Label, place.Home, place.File}, "|"))
		if place.Optional != (place.Label == "claude ~") {
			t.Errorf("%s is optional: %v", place.Label, place.Optional)
		}
	}
	wantTexts(t, "the places", got,
		"claude|claude ~||/home/me/.claude.json",
		"claude|claude ~/.claude|/home/me/.claude|/home/me/.claude/.claude.json",
		"claude|claude ~/.claude-work|/home/me/.claude-work|/home/me/.claude-work/.claude.json",
		"codex|codex||/codex/config.toml",
		"pi|pi||/home/me/.pi/agent/mcp.json",
		"antigravity|antigravity||/home/me/.gemini/config/mcp_config.json")
	var names []string
	for _, kind := range mcp.Kinds() {
		names = append(names, strings.Join(mcp.Executables(kind), " "))
	}
	wantTexts(t, "the executables", names, "claude", "codex", "pi", "antigravity agy")
}

func TestARegistryIsReadAsItsAgentWritesIt(t *testing.T) {
	const urls = `{"numStartups": 3, "mcpServers": {"docs": {"type": "http", "url": "https://docs"}, "program": {"command": "x"}}}`
	for kind, text := range map[string]string{
		mcp.Claude: urls, mcp.Pi: urls,
		mcp.Antigravity: `{"mcpServers": {"docs": {"serverUrl": "https://docs", "url": "https://other"}, "program": {"command": "x"}}}`,
		mcp.Codex:       "model = \"x\"\n[mcp_servers.docs]\nurl = \"https://docs\"\n[mcp_servers.program]\ncommand = \"x\"\nargs = [\"-y\"]\n",
	} {
		got, err := mcp.ReadRegistry(kind, []byte(text))
		if err != nil || len(got) != 2 || got["docs"] != "https://docs" || got["program"] != "" {
			t.Errorf("%s = %v, %v", kind, got, err)
		}
	}
}

func TestARegistryThatCannotBeReadIsNoEmptyOne(t *testing.T) {
	for _, kind := range mcp.Kinds() {
		if got, err := mcp.ReadRegistry(kind, nil); err != nil || got == nil || len(got) != 0 {
			t.Errorf("no file of %s = %v, %v", kind, got, err)
		}
		if got, err := mcp.ReadRegistry(kind, []byte("{broken")); err == nil {
			t.Errorf("a broken file of %s = %v", kind, got)
		}
	}
	for _, text := range []string{"", "null", "[]", `{"mcpServers": []}`, `{"mcpServers": {"x": 1}}`} {
		if got, err := mcp.ReadRegistry(mcp.Claude, []byte(text)); err == nil {
			t.Errorf("%q = %v", text, got)
		}
	}
	if got, err := mcp.ReadRegistry(mcp.Claude, []byte(`{"numStartups": 3}`)); err != nil || len(got) != 0 {
		t.Errorf("a file without servers = %v, %v", got, err)
	}
}
