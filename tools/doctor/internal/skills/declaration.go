// Package skills decides which skills this machine must hold and how each
// one reaches the agent homes: the declaration, the skills CLI's own lock,
// and the placement in a home (glossary/: AgentHomeWrites).
//
// The package is pure: values in, values and lines out.
package skills

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/goccy/go-json"
)

// SelfSource is the repository of the self-authored skills. They win every
// name collision.
const SelfSource = "hironow/skills"

// Declaration is where the declared skills are committed, below the checkout.
const Declaration = "dump/harness/skill-lock.json"

const (
	resolvedByKey  = "installed"
	resolvedByPath = "skillPath"
)

// Record is one declared skill.
type Record struct {
	InstalledDir    string `json:"installed_dir"`
	UpstreamName    string `json:"upstream_name"`
	LockKey         string `json:"lock_key"`
	Source          string `json:"source"`
	SkillPath       string `json:"skill_path"`
	SkillFolderHash string `json:"skill_folder_hash"`
	ResolvedBy      string `json:"resolved_by"`
}

func (r Record) ours() bool { return r.Source == SelfSource }

type declaration struct {
	Version int      `json:"version"`
	Skills  []Record `json:"skills"`
}

// ParseDeclaration reads the committed declaration. A record that names no
// folder directly under a home's skills folder is refused: what it names is
// replaced and removed.
func ParseDeclaration(raw []byte) ([]Record, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var read declaration
	if err := decoder.Decode(&read); err != nil {
		return nil, err
	}
	if read.Skills == nil {
		return nil, errors.New("it has no `skills` list")
	}
	for i, record := range read.Skills {
		if !folderName(record.InstalledDir) || record.Source == "" || record.LockKey == "" || record.SkillPath == "" {
			return nil, fmt.Errorf("skills[%d] needs a folder name, a lock key, a source and a skill path", i)
		}
	}
	return read.Skills, nil
}

// folderName says whether name is one folder directly under another, and not
// a hidden one.
func folderName(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".") && !strings.ContainsAny(name, `/\:`)
}

// RenderDeclaration writes the declaration as it is committed.
func RenderDeclaration(records []Record) ([]byte, error) {
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")
	if records == nil {
		records = []Record{}
	}
	if err := encoder.Encode(declaration{Version: 1, Skills: records}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Installed is one skill in the skills CLI's own lock on this machine.
type Installed struct {
	Key        string `json:"-"`
	Source     string `json:"source"`
	SkillPath  string `json:"skillPath"`
	FolderHash string `json:"skillFolderHash"`
}

// upstreamName is the folder a skill has in its own repository.
func (i Installed) upstreamName() string {
	parts := strings.Split(strings.TrimRight(i.SkillPath, "/"), "/")
	return parts[max(len(parts)-2, 0)]
}

// ParseMachineLock reads the skills CLI's lock, in the order the CLI wrote
// it: the first of two equal registrations is the one that counts. No file
// (nil) means that the CLI has installed nothing yet.
func ParseMachineLock(raw []byte) ([]Installed, error) {
	if raw == nil {
		return nil, nil
	}
	var lock struct {
		Skills json.RawMessage `json:"skills"`
	}
	if err := json.Unmarshal(raw, &lock); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(lock.Skills))
	if open, err := decoder.Token(); err != nil || open != json.Delim('{') {
		return nil, errors.New("it has no `skills` table")
	}
	var installed []Installed
	for decoder.More() {
		key, err := decoder.Token()
		if err != nil {
			return nil, err
		}
		entry := Installed{Key: fmt.Sprint(key)}
		if err := decoder.Decode(&entry); err != nil {
			return nil, err
		}
		installed = append(installed, entry)
	}
	return installed, nil
}

// Normalize turns the CLI's lock into the records to declare, sorted by
// folder. A key that is a folder in the store names it; otherwise the
// skill's folder in its repository does. A lock entry that matches no folder
// is left out. Two entries for one folder give one record: ours before
// another source, then the entry whose key is the folder itself.
func Normalize(installed []Installed, folders map[string]bool) (records []Record, notes []string) {
	chosen := map[string]Record{}
	for _, entry := range installed {
		record := Record{
			UpstreamName: entry.upstreamName(), LockKey: entry.Key, Source: entry.Source,
			SkillPath: entry.SkillPath, SkillFolderHash: entry.FolderHash,
		}
		switch {
		case folders[entry.Key]:
			record.InstalledDir, record.ResolvedBy = entry.Key, resolvedByKey
		case folders[record.UpstreamName]:
			record.InstalledDir, record.ResolvedBy = record.UpstreamName, resolvedByPath
		default:
			notes = append(notes, "⚠️  skipping unresolved lock entry: '"+entry.Key+"'")
			continue
		}
		before, taken := chosen[record.InstalledDir]
		if taken && !outranks(record, before) {
			continue
		}
		if taken && before.Source != record.Source {
			notes = append(notes, fmt.Sprintf("⚠️  %s: %s wins over %s", record.InstalledDir, record.Source, before.Source))
		}
		chosen[record.InstalledDir] = record
	}
	for _, record := range chosen {
		records = append(records, record)
	}
	slices.SortFunc(records, func(a, b Record) int { return cmp.Compare(a.InstalledDir, b.InstalledDir) })
	return records, notes
}

func outranks(candidate, before Record) bool {
	if candidate.ours() != before.ours() {
		return candidate.ours()
	}
	return candidate.ResolvedBy == resolvedByKey && before.ResolvedBy != resolvedByKey
}

// Collisions names our skills that another source would shadow, by its
// folder or by its upstream name.
func Collisions(records []Record) []string {
	ours := map[string]bool{}
	for _, record := range records {
		if record.ours() {
			ours[record.InstalledDir] = true
		}
	}
	taken := map[string]bool{}
	for _, record := range records {
		if record.ours() {
			continue
		}
		for _, name := range []string{record.InstalledDir, record.UpstreamName} {
			if ours[name] {
				taken[name] = true
			}
		}
	}
	return sorted(taken)
}

// DroppedSelf names our records that the committed declaration has and the
// new one does not carry from our source. The CLI's lock replaces a
// same-named key, so another source can erase ours without a word.
func DroppedSelf(committed, dumped []Record) []string {
	now := map[string]string{}
	for _, record := range dumped {
		now[record.InstalledDir] = record.Source
	}
	dropped := map[string]bool{}
	for _, record := range committed {
		if record.ours() && now[record.InstalledDir] != SelfSource {
			dropped[record.InstalledDir] = true
		}
	}
	return sorted(dropped)
}

// Visibility says whether a source repository may be named in public.
type Visibility int

const (
	Unconfirmed Visibility = iota
	Public
	Private
)

// VisibilityOf reads GitHub's answer to "is it private".
func VisibilityOf(answer string) Visibility {
	switch strings.TrimSpace(answer) {
	case "false":
		return Public
	case "true":
		return Private
	}
	return Unconfirmed
}

// Withhold splits the records by their source. The declaration is public, so
// a skill from a private repository would leak that repository's name.
func Withhold(records []Record, visibility map[string]Visibility) (declared []Record, private, unconfirmed []string) {
	unknown := map[string]bool{}
	for _, record := range records {
		switch visibility[record.Source] {
		case Public:
			declared = append(declared, record)
		case Private:
			private = append(private, record.InstalledDir)
		case Unconfirmed:
			unknown[record.Source] = true
		}
	}
	return declared, private, sorted(unknown)
}

// CountOurs counts the self-authored records.
func CountOurs(records []Record) int {
	count := 0
	for _, record := range records {
		if record.ours() {
			count++
		}
	}
	return count
}

// Sources lists every source once, sorted.
func Sources(records []Record) []string {
	all := map[string]bool{}
	for _, record := range records {
		all[record.Source] = true
	}
	return sorted(all)
}

func sorted(set map[string]bool) []string {
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}
