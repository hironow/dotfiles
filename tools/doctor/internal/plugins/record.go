package plugins

import (
	"maps"
	"slices"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
)

// RecordFile is in every Claude home and belongs to dotfiles.
const RecordFile = "claude-plugins.sync-state.json"

// Record is what dotfiles remembers about one Claude home.
type Record struct {
	// Broken says that the file could not be read. It is then neither
	// "evaluated" nor "not yet": no migration runs, and the file stays.
	Broken bool

	evaluated []string
	schemas   map[string]schema
}

// schema is what a plugin's settings needed under one state of its install.
type schema struct {
	Key    string   `json:"key"`
	Needed []string `json:"needed"`
}

// ParseRecord reads the file. No text is a home without one. A bad cache is
// only a cache: it is dropped and not reported.
func ParseRecord(text []byte) Record {
	if text == nil {
		return Record{}
	}
	var file struct {
		Retired json.RawMessage `json:"retired"`
		Schemas json.RawMessage `json:"schemas"`
	}
	var evaluated []string
	if json.Unmarshal(text, &file) != nil || string(text) == "null" {
		return Record{Broken: true}
	}
	if file.Retired != nil && (json.Unmarshal(file.Retired, &evaluated) != nil || evaluated == nil) {
		return Record{Broken: true}
	}
	record := Record{evaluated: evaluated, schemas: map[string]schema{}}
	var cached map[string]json.RawMessage
	if json.Unmarshal(file.Schemas, &cached) != nil {
		return record
	}
	for plugin, raw := range cached {
		var one schema
		if json.Unmarshal(raw, &one) == nil && one.Needed != nil {
			record.schemas[plugin] = one
		}
	}
	return record
}

// Problems say that the file is broken.
func (r Record) Problems() []string {
	if !r.Broken {
		return nil
	}
	return []string{"cannot read " + RecordFile + ", so no migration runs here and the file stays as it is"}
}

func (r Record) pending(migration Migration) bool {
	return !r.Broken && !slices.Contains(r.evaluated, migration.ID)
}

// After is the text of the file after a run, or none when nothing is to be
// written. A migration counts as done once all its plugins are off, whatever
// else is still wrong in the home.
func (r Record) After(d Declared, listed []Installed, answers Answers) ([]byte, error) {
	if r.Broken {
		return nil, nil
	}
	done := slices.Clone(r.evaluated)
	for _, migration := range d.Retired {
		stillOn := slices.ContainsFunc(migration.Plugins, func(plugin string) bool { return on(listed, plugin) })
		if r.pending(migration) && !stillOn {
			done = append(done, migration.ID)
		}
	}
	schemas := map[string]schema{}
	maps.Copy(schemas, r.schemas)
	for _, plugin := range d.Plugins {
		installed, found := userInstall(listed, plugin)
		if needed, read := answers.needed(plugin); found && installed.key() != "" && read {
			schemas[plugin] = schema{Key: installed.key(), Needed: needed}
		}
	}
	unchanged := maps.EqualFunc(schemas, r.schemas, func(a, b schema) bool {
		return a.Key == b.Key && slices.Equal(a.Needed, b.Needed)
	})
	if len(done) == len(r.evaluated) && unchanged {
		return nil, nil
	}
	slices.Sort(done)
	text, err := json.Marshal(map[string]any{"retired": append([]string{}, done...), "schemas": schemas})
	return append(text, '\n'), err
}

// key is the state of an install under which its settings stay the same. A
// plugin read from a folder has none: the folder can change at any time.
func (i Installed) key() string {
	if i.ReadFromFolder != "" {
		return ""
	}
	return i.Version + "|" + i.LastUpdated
}

// Answers are what `configure --json` said about each plugin that was asked.
type Answers map[string]machine.Answer

// SettingsQuery asks a home for the settings of a plugin.
func SettingsQuery(plugin string) []string {
	return []string{"claude", "plugin", "configure", plugin, "--json"}
}

// needed are the options without a default. Such a plugin may need settings
// of each home; whether an option is really required is not judged (ADR-0057).
func (a Answers) needed(plugin string) ([]string, bool) {
	answer, asked := a[plugin]
	var printed struct {
		Schema map[string]json.RawMessage `json:"schema"`
	}
	if !asked || reconcile.Read(SettingsQuery(plugin), answer, &printed) != nil || printed.Schema == nil {
		return nil, false
	}
	names := []string{}
	for _, name := range slices.Sorted(maps.Keys(printed.Schema)) {
		var option map[string]json.RawMessage
		if json.Unmarshal(printed.Schema[name], &option) != nil || option["default"] == nil {
			names = append(names, name)
		}
	}
	return names, true
}

// known is what an earlier run read under the same state of the install.
func (r Record) known(installed Installed) ([]string, bool) {
	cached, found := r.schemas[installed.ID]
	if !found || installed.key() == "" || cached.Key != installed.key() {
		return nil, false
	}
	return cached.Needed, true
}

// ToAsk names the plugins whose settings have to be read. One that is not
// installed is left out: PluginSteps reports it.
func (d Declared) ToAsk(listed []Installed, record Record) []string {
	var ask []string
	for _, plugin := range d.Plugins {
		installed, found := userInstall(listed, plugin)
		if _, known := record.known(installed); found && !known {
			ask = append(ask, plugin)
		}
	}
	return ask
}

// SettingsProblems name the shared plugins that may need settings of each
// home: the shared set has to work without them (ADR-0057).
func (d Declared) SettingsProblems(listed []Installed, record Record, answers Answers) []string {
	var problems []string
	for _, plugin := range d.Plugins {
		installed, found := userInstall(listed, plugin)
		if !found {
			continue
		}
		needed, known := record.known(installed)
		if !known {
			needed, known = answers.needed(plugin)
		}
		switch {
		case !known:
			problems = append(problems, "cannot read `"+command(SettingsQuery(plugin))+"`")
		case len(needed) > 0:
			problems = append(problems, plugin+" has options without a default ("+list(needed)+
				"); it may need per-home settings, so it stays out of the shared set (ADR 0057)")
		}
	}
	return problems
}
