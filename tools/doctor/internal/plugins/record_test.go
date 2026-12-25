package plugins_test

import (
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/plugins"
)

const shared = `{
	"marketplaces": {"m": "o/m"},
	"plugins": ["a@m", "b@m"],
	"retired": {"first": ["x@m", "y@m"], "second": ["z@m"]}
}`

func user(id, version, updated string) plugins.Installed {
	return plugins.Installed{ID: id, Scope: "user", Version: version, LastUpdated: updated, Enabled: true}
}

func wantRecord(t *testing.T, what string, record plugins.Record, listed []plugins.Installed, answers plugins.Answers, want string) {
	t.Helper()
	text, err := record.After(parse(t, shared, "/x"), listed, answers)
	if err != nil || string(text) != want {
		t.Errorf("%s: the record is %q (%v), want %q", what, text, err, want)
	}
}

func TestAMigrationIsDoneOnceAllItsPluginsAreOff(t *testing.T) {
	off := user("y@m", "1", "")
	off.Enabled = false
	wantRecord(t, "one plugin still on", plugins.Record{}, []plugins.Installed{off, user("x@m", "1", "")}, nil,
		`{"retired":["second"],"schemas":{}}`+"\n")
	wantRecord(t, "all off", plugins.ParseRecord([]byte(`{"retired": ["second"]}`)), []plugins.Installed{off}, nil,
		`{"retired":["first","second"],"schemas":{}}`+"\n")
	wantRecord(t, "nothing new", plugins.ParseRecord([]byte(`{"retired": ["second", "first"]}`)), []plugins.Installed{user("z@m", "1", "")}, nil, "")
}

func TestABrokenRecordRunsNoMigrationAndStaysAsItIs(t *testing.T) {
	listed := []plugins.Installed{user("a@m", "1", ""), user("b@m", "1", ""), user("x@m", "1", "")}
	for name, text := range map[string]string{
		"no JSON": `{`, "empty": ``, "null": `null`, "a list": `[]`, "retired is null": `{"retired": null}`,
		"retired is a text": `{"retired": "first"}`, "a number": `{"retired": [1]}`,
	} {
		record := plugins.ParseRecord([]byte(text))
		wantTexts(t, name, record.Problems(), "cannot read claude-plugins.sync-state.json, so no migration runs here and the file stays as it is")
		wantSteps(t, name, parse(t, shared, "/x").PluginSteps(listed, record))
		wantRecord(t, name, record, nil, nil, "")
	}
	for name, text := range map[string]string{"only a cache": `{"schemas": {}}`, "a broken cache": `{"retired": [], "schemas": [1]}`} {
		if record := plugins.ParseRecord([]byte(text)); record.Broken || record.Problems() != nil {
			t.Errorf("%s is broken: %+v", name, record)
		}
	}
	wantTexts(t, "a home without a record", plugins.ParseRecord(nil).Problems())
	wantSteps(t, "a home without a record", parse(t, shared, "/x").PluginSteps(listed, plugins.ParseRecord(nil)),
		"x@m is retired by first: claude plugin disable x@m --scope user")
}

func TestSettingsAreReadOncePerInstall(t *testing.T) {
	declared := parse(t, shared, "/x")
	listed := []plugins.Installed{user("a@m", "1", "monday"), user("b@m", "2", "monday")}
	answers := plugins.Answers{
		"a@m": said(`{"schema": {"token": {}, "color": {"default": null}, "odd": 1, "area": {"type": "string"}}}`),
		"b@m": said(`{"schema": {}}`),
	}
	const needs = "a@m has options without a default (area, odd, token); it may need per-home settings, so it stays out of the shared set (ADR 0057)"
	const written = `{"retired":["first","second"],"schemas":{"a@m":{"key":"1|monday","needed":["area","odd","token"]},"b@m":{"key":"2|monday","needed":[]}}}` + "\n"

	wantTexts(t, "the first run asks", declared.ToAsk(listed, plugins.Record{}), "a@m", "b@m")
	wantTexts(t, "the first run says", declared.SettingsProblems(listed, plugins.Record{}, answers), needs)
	wantRecord(t, "the first run", plugins.Record{}, listed, answers, written)

	second := plugins.ParseRecord([]byte(written))
	wantTexts(t, "the second run asks", declared.ToAsk(listed, second))
	wantTexts(t, "the second run says", declared.SettingsProblems(listed, second, nil), needs)
	wantRecord(t, "the second run", second, listed, nil, "")

	updated := []plugins.Installed{user("a@m", "1", "tuesday"), user("b@m", "2", "monday")}
	wantTexts(t, "an update asks", declared.ToAsk(updated, second), "a@m")
	wantRecord(t, "an update", second, updated, plugins.Answers{"a@m": said(`{"schema": {}}`)},
		`{"retired":["first","second"],"schemas":{"a@m":{"key":"1|tuesday","needed":[]},"b@m":{"key":"2|monday","needed":[]}}}`+"\n")
	wantRecord(t, "an update with the same settings", second, []plugins.Installed{listed[0], user("b@m", "2", "tuesday")},
		plugins.Answers{"b@m": said(`{"schema": {}}`)},
		`{"retired":["first","second"],"schemas":{"a@m":{"key":"1|monday","needed":["area","odd","token"]},"b@m":{"key":"2|tuesday","needed":[]}}}`+"\n")
}

func TestAPluginReadFromAFolderIsReadEveryTime(t *testing.T) {
	declared := parse(t, shared, "/x")
	local := user("a@m", "1", "monday")
	local.ReadFromFolder = "/x/plugins/a"
	record := plugins.ParseRecord([]byte(`{"retired": ["first", "second"], "schemas": {"a@m": {"key": "", "needed": ["old"]}}}`))
	wantTexts(t, "a folder asks", declared.ToAsk([]plugins.Installed{local}, record), "a@m")
	wantRecord(t, "a folder", record, []plugins.Installed{local}, plugins.Answers{"a@m": said(`{"schema": {}}`)}, "")
	wantTexts(t, "a folder says", declared.SettingsProblems([]plugins.Installed{local}, record, plugins.Answers{"a@m": said(`{"schema": {}}`)}))
}

func TestSettingsThatCannotBeReadAreNoPass(t *testing.T) {
	declared := parse(t, shared, "/x")
	listed := []plugins.Installed{user("a@m", "1", "monday")}
	const unread = "cannot read `claude plugin configure a@m --json`"
	for name, answers := range map[string]plugins.Answers{
		"nobody asked": nil,
		"a failure":    {"a@m": failed("no such plugin")},
		"no JSON":      {"a@m": said("hello")},
		"no schema":    {"a@m": said("{}")},
		"a list":       {"a@m": said(`{"schema": []}`)},
	} {
		wantTexts(t, name, declared.SettingsProblems(listed, plugins.Record{}, answers), unread)
		wantRecord(t, name, plugins.ParseRecord([]byte(`{"retired": ["first", "second"]}`)), listed, answers, "")
	}
	wantTexts(t, "a plugin that is not installed", declared.SettingsProblems(nil, plugins.Record{}, nil))
	wantTexts(t, "it is not asked either", declared.ToAsk(nil, plugins.Record{}))
	broken := plugins.ParseRecord([]byte(`{"schemas": {"a@m": {"key": "1|monday"}, "b@m": 3}}`))
	wantTexts(t, "a cache without an answer", declared.ToAsk(listed, broken), "a@m")
}
