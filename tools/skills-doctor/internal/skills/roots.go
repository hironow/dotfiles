package skills

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-json"
)

// notEntered are folders a search for skills does not enter. Inside a skill
// every folder but .git is read.
var notEntered = map[string]bool{".git": true, "node_modules": true, ".venv": true, "site-packages": true}

// Enters says whether a walk goes into the folder called name.
func Enters(name string, insideSkill bool) bool {
	return name != ".git" && (insideSkill || !notEntered[name])
}

// Projects returns the project folders that a .claude.json file of Claude Code
// records.
func Projects(data []byte) ([]string, error) {
	var config struct {
		Projects map[string]json.RawMessage `json:"projects"`
	}
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("not JSON: %w", err)
	}
	return slices.Sorted(maps.Keys(config.Projects)), nil
}

var driveRoot = regexp.MustCompile(`^[a-z]:$`)

// TooWide says that p must not be walked: a filesystem root, the home folder
// or a parent of it, a network share (//server or \\server), or a path that is
// not absolute. Letter case is ignored, as macOS and Windows do.
func TooWide(p, home string) bool {
	slash := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, `\`, "/")) }
	p, home = slash(p), path.Clean(slash(home))
	if strings.HasPrefix(p, "//") {
		return true
	}
	p = path.Clean(p)
	if !path.IsAbs(p) && (len(p) < 2 || p[1] != ':') {
		return true
	}
	return p == "/" || driveRoot.MatchString(p) || p == home || strings.HasPrefix(home, p+"/")
}

// Outermost drops each folder that the walk of another one reaches.
func Outermost(dirs []string) []string {
	sorted := slices.Compact(slices.Sorted(slices.Values(dirs)))
	var out []string
	for _, d := range sorted {
		reached := slices.ContainsFunc(out, func(outer string) bool {
			rest, inside := strings.CutPrefix(d, outer+"/")
			return inside && !slices.ContainsFunc(strings.Split(rest, "/"), func(s string) bool { return !Enters(s, false) })
		})
		if !reached {
			out = append(out, d)
		}
	}
	return out
}
