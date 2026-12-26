package skills

import (
	"errors"
	"path"
	"slices"
	"strings"
)

// Store is where the skills CLI keeps the skills, and MachineLock is its own
// lock, both below the user's home. Only the CLI writes them.
const (
	Store       = ".agents/skills"
	MachineLock = ".agents/.skill-lock.json"
)

// CliVersionFile holds the pinned version of the skills CLI, below the
// checkout. An unpinned CLI would make restore drift between machines.
const CliVersionFile = "dump/harness/skills-cli-version.txt"

// RestoreOrder puts ours last: whatever the CLI does with a same-named
// folder, the store ends up with ours.
func RestoreOrder(records []Record) []Record {
	var others, ours []Record
	for _, record := range records {
		if record.ours() {
			ours = append(ours, record)
		} else {
			others = append(others, record)
		}
	}
	return slices.Concat(others, ours)
}

// ToInstall lists the records the store does not hold as declared: the
// folder is missing, or it is one of ours and the CLI installed it from
// somewhere else.
func ToInstall(records []Record, installed []Installed, folders map[string]bool) []Record {
	source := sourceByFolder(installed)
	var wanted []Record
	for _, record := range RestoreOrder(records) {
		if !folders[record.InstalledDir] || (record.ours() && source[record.InstalledDir] != SelfSource) {
			wanted = append(wanted, record)
		}
	}
	return wanted
}

func sourceByFolder(installed []Installed) map[string]string {
	source := map[string]string{}
	for _, entry := range installed {
		source[entry.Key] = entry.Source
		if name := entry.upstreamName(); source[name] == "" {
			source[name] = entry.Source
		}
	}
	return source
}

// FromElsewhere says whether the CLI holds a declared skill from another
// source. An update then fetches that one, and its hash is not the declared
// skill's.
func FromElsewhere(installed []Installed, record Record) bool {
	return slices.ContainsFunc(installed, func(i Installed) bool { return i.Key == record.LockKey && i.Source != record.Source })
}

// InstalledHash is the folder hash the CLI recorded for a declared skill, or
// "" when it recorded none.
func InstalledHash(installed []Installed, record Record) string {
	for _, entry := range installed {
		if entry.Key == record.LockKey {
			return entry.FolderHash
		}
	}
	for _, entry := range installed {
		if entry.Source == record.Source && entry.SkillPath == record.SkillPath {
			return entry.FolderHash
		}
	}
	return ""
}

// Movement is what an update did to one skill.
type Movement int

const (
	NotUpdated Movement = iota
	AlreadyNewest
	Moved
)

// MovementTo compares the hash the CLI has now with the declared one. No
// hash means that the CLI recorded no update.
func (r Record) MovementTo(hash string) Movement {
	switch hash {
	case "":
		return NotUpdated
	case r.SkillFolderHash:
		return AlreadyNewest
	}
	return Moved
}

// WithHash is the declaration after one skill moved to a new folder hash.
func WithHash(records []Record, moved Record, hash string) []Record {
	changed := slices.Clone(records)
	for i := range changed {
		if changed[i] == moved {
			changed[i].SkillFolderHash = hash
		}
	}
	return changed
}

// Find looks up a declared skill by its folder.
func Find(records []Record, folder string) (Record, bool) {
	i := slices.IndexFunc(records, func(r Record) bool { return r.InstalledDir == folder })
	if i < 0 {
		return Record{}, false
	}
	return records[i], true
}

// Cli builds the calls of the skills CLI at one pinned version.
type Cli struct{ Version string }

// ParseCliVersion reads the pinned version.
func ParseCliVersion(text string) (Cli, error) {
	version := strings.TrimSpace(text)
	if version == "" || strings.ContainsAny(version, " \t\r\n") {
		return Cli{}, errors.New(CliVersionFile + " must hold one version of the skills CLI")
	}
	return Cli{Version: version}, nil
}

// Add installs one skill into the store. The CLI knows a skill by the name
// it recorded as the lock key, not by the skill's folder. `-a universal`
// limits the write to the store: otherwise the CLI installs into every agent
// it detects, and deletes a same-named folder there without comparing it.
func (c Cli) Add(record Record) []string { return c.add(record, record.Source) }

func (c Cli) add(record Record, source string) []string {
	return []string{"bunx", "skills@" + c.Version, "add", source, "-g", "-s", record.LockKey, "-y", "-a", "universal"}
}

// AddFromFolder is the second try for a skill the CLI did not find from the
// root of its repository. The CLI lists one skill folder and stops, so a
// repository that keeps other skills there hides the one it publishes
// elsewhere; naming the folder points the CLI at it. The source is empty for
// a skill at the root, which has no second try.
func (c Cli) AddFromFolder(record Record) (command []string, source string) {
	folder := path.Dir(path.Dir(record.SkillPath))
	if folder == "." || folder == "/" {
		return nil, ""
	}
	source = record.Source + "/" + folder
	return c.add(record, source), source
}

// UpdateAll refreshes every skill in the store from its source.
func (c Cli) UpdateAll() []string {
	return []string{"bunx", "skills@" + c.Version, "update", "-g", "-y"}
}

// UpdateOne moves one skill to its upstream HEAD. The CLI takes no ref, so a
// skill can only move forward.
func (c Cli) UpdateOne(record Record) []string {
	return []string{"bunx", "skills@" + c.Version, "update", record.LockKey, "-g", "-y"}
}
