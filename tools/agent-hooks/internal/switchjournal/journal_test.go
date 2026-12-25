package switchjournal

import (
	_ "embed"
	"reflect"
	"strings"
	"testing"

	"github.com/goccy/go-json/jsontext"
	json "github.com/goccy/go-json/v2"
)

//go:embed testdata/journal-cases.json
var journalCases []byte

var posix = Place{OS: "linux", Binary: "agent-hook", Data: "/d", State: "/s"}

func canonical(t *testing.T, text []byte) string {
	t.Helper()
	value := jsontext.Value(text).Clone()
	if err := value.Canonicalize(); err != nil {
		t.Fatal(err)
	}
	return string(value)
}

// scripts/agent_hook_wiring.py reads the same table
// (tests/unit/test_agent_hook_cases.py), so either side recovers what the
// other began.
func TestParseFollowsTheSharedCases(t *testing.T) {
	var table struct {
		About string `json:"about"`
		Cases []struct {
			Name     string         `json:"name"`
			File     string         `json:"file"`
			Document jsontext.Value `json:"document"`
			Text     string         `json:"text"`
			Reads    bool           `json:"reads"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(journalCases, &table, json.RejectUnknownMembers(true)); err != nil || len(table.Cases) == 0 {
		t.Fatalf("journal cases: %v", err)
	}
	for _, c := range table.Cases {
		t.Run(c.Name, func(t *testing.T) {
			text := []byte(c.Text)
			if c.Document != nil {
				text = c.Document
			}
			journal, err := Parse(text, HomeOf(c.File), posix)
			if (err == nil) != c.Reads {
				t.Fatalf("read: %v, want %v (%v)", err == nil, c.Reads, err)
			}
			if err != nil {
				if !reflect.DeepEqual(journal, Journal{}) {
					t.Errorf("a journal came with the refusal: %+v", journal)
				}
				return
			}
			if got, want := canonical(t, journal.Bytes()), canonical(t, text); got != want {
				t.Errorf("written %s, want %s", got, want)
			}
		})
	}
}

func TestAJournalOnWindows(t *testing.T) {
	at := Place{OS: "windows", Binary: "agent-hook.exe", Data: `C:\d`, State: `C:\s`}
	const release = `C:\d\releases\1111111111111111\agent-hook.exe`
	journal := func() Journal {
		return Journal{
			Home: "codex", Kind: Register, Stage: File,
			Release: &Release{release, "1111111111111111", strings.Repeat("a", 64)},
			Link:    &LinkChange{`C:\d\current\codex\agent-hook.exe`, "", release},
			File:    FileChange{`C:\h\.codex\hooks.json`, nil, []byte("{}\n")},
			Mark:    MarkChange{`C:\s\uninstalled\codex`, false, false},
		}
	}
	for name, c := range map[string]struct {
		change func(*Journal)
		want   string
	}{
		"as it is written": {func(*Journal) {}, ""},
		"forward slashes": {func(j *Journal) {
			j.Release.Path = strings.ReplaceAll(release, `\`, "/")
			j.Link.New = j.Release.Path
		}, ""},
		"no drive":            {func(j *Journal) { j.File.Path = `\h\hooks.json` }, "file.path: expected an absolute path"},
		"a share":             {func(j *Journal) { j.File.Path = `\\server\h\hooks.json` }, "file.path: expected an absolute path"},
		"a POSIX path":        {func(j *Journal) { j.File.Path = "/h/hooks.json" }, "file.path: expected an absolute path"},
		"a NUL":               {func(j *Journal) { j.File.Path = "C:\\h\x00" }, "file.path: expected an absolute path"},
		"no .exe":             {func(j *Journal) { j.Release.Path = strings.TrimSuffix(release, ".exe"); j.Link.New = j.Release.Path }, "release.path does not match release.id"},
		"a release of no one": {func(j *Journal) { j.Release.Path = `C:agent-hook.exe`; j.Link.New = j.Release.Path }, "release.path: expected an absolute path"},
	} {
		written := journal()
		c.change(&written)
		read, err := Parse(written.Bytes(), "codex", at)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if err == nil && !reflect.DeepEqual(read, written) {
			t.Errorf("%s: read %+v, want %+v", name, read, written)
		}
	}
	if got := at.Journal("codex"); got != `C:\s\switch-codex.json` {
		t.Errorf("the journal is %s", got)
	}
}

func TestAFileNameNamesItsHome(t *testing.T) {
	for name, want := range map[string]string{
		"switch-work-a.json": "work-a", "switch-.json": "", "switch.lock": "",
		"switch-codex.json.tmp": "", "xswitch-codex.json": "",
	} {
		if got := HomeOf(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if got := HomeOf("switch-codex.json"); posix.Journal(got) != "/s/switch-codex.json" {
		t.Errorf("the name does not come back: %s", posix.Journal(got))
	}
}

func TestWhereTheWiringIs(t *testing.T) {
	windows := Place{OS: "windows", Binary: "agent-hook.exe", Data: `C:\d`, State: `C:\s`}
	for _, c := range []struct{ got, want string }{
		{posix.File("/h/.codex", "hooks.json"), "/h/.codex/hooks.json"},
		{posix.Release("ab"), "/d/releases/ab"},
		{posix.Link("codex"), "/d/current/codex/agent-hook"},
		{posix.Mark("codex"), "/s/uninstalled/codex"},
		{posix.Journal("codex"), "/s/switch-codex.json"},
		{windows.File(`C:\h\.codex`, "hooks.json"), `C:\h\.codex\hooks.json`},
		{windows.Release("ab"), `C:\d\releases\ab`},
		{windows.Link("codex"), `C:\d\current\codex\agent-hook.exe`},
		{windows.Mark("codex"), `C:\s\uninstalled\codex`},
		{windows.Journal("codex"), `C:\s\switch-codex.json`},
	} {
		if c.got != c.want {
			t.Errorf("%s, want %s", c.got, c.want)
		}
	}
}
