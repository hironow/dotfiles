package skills

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-json"
)

// The two lock files of the skills CLI: one per user, one per project.
const (
	GlobalLock  = ".skill-lock.json"
	ProjectLock = "skills-lock.json"
)

// IsLock says whether p is a lock file of the skills CLI.
func IsLock(p string) bool {
	return path.Base(p) == GlobalLock || path.Base(p) == ProjectLock
}

// LockEntry is one skill a lock file records.
type LockEntry struct {
	Lock       string // slash path of the lock file
	Name       string
	Source     string
	SourceType string
	SourceURL  string
}

// ParseLock reads either lock file. Both have the fields used here.
func ParseLock(lock string, data []byte) ([]LockEntry, error) {
	var file struct {
		Skills map[string]struct {
			Source     string `json:"source"`
			SourceType string `json:"sourceType"`
			SourceURL  string `json:"sourceUrl"`
		} `json:"skills"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, fmt.Errorf("not JSON: %w", err)
	}
	out := make([]LockEntry, 0, len(file.Skills))
	for name, s := range file.Skills {
		out = append(out, LockEntry{Lock: lock, Name: name, Source: s.Source, SourceType: s.SourceType, SourceURL: s.SourceURL})
	}
	slices.SortFunc(out, func(a, b LockEntry) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

var repository = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// Repository is the owner/name on GitHub the entry came from, or "" when it
// came from elsewhere or the name could be read as an option or a path.
func (e LockEntry) Repository() string {
	if e.SourceType != "github" || !repository.MatchString(e.Source) {
		return ""
	}
	return e.Source
}

var notInFolderName = regexp.MustCompile(`[^a-z0-9._]+`)

// parents are the folders the skills CLI installs the entry in.
func (e LockEntry) parents(home string) []string {
	base := path.Dir(e.Lock)
	parents := []string{path.Join(base, ".agents/skills"), path.Join(base, ".claude/skills")}
	if path.Base(e.Lock) == GlobalLock {
		parents = []string{path.Join(base, "skills")}
		if path.Base(base) != ".agents" { // the lock is under XDG_STATE_HOME
			parents = append(parents, path.Join(home, ".agents/skills"))
		}
	}
	return parents
}

// folder is what the skills CLI makes of the name: lower case with hyphens.
func (e LockEntry) folder() string {
	return strings.Trim(notInFolderName.ReplaceAllString(strings.ToLower(e.Name), "-"), "-.")
}

// Places are the paths where the entry can be installed. One can be a link.
func (e LockEntry) Places(home string) []string {
	var out []string
	for _, parent := range e.parents(home) {
		out = append(out, path.Join(parent, e.folder()))
		if named := path.Join(parent, e.Name); path.Dir(named) == parent {
			out = append(out, named)
		}
	}
	return out
}

// InstalledDir finds the folder of a lock entry among the skill folders that
// were found, or returns "". links holds the real path of each of the entry's
// Places that is a link.
func InstalledDir(e LockEntry, home string, dirs []string, links map[string]string) string {
	for _, parent := range e.parents(home) {
		for _, dir := range dirs {
			name := path.Base(dir)
			if path.Dir(dir) == parent && (strings.EqualFold(name, e.Name) || name == e.folder()) {
				return dir
			}
		}
	}
	for _, place := range e.Places(home) {
		if real, linked := links[place]; linked && slices.Contains(dirs, real) {
			return real
		}
	}
	return ""
}
