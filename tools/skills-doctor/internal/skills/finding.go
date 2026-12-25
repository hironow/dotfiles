package skills

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strings"
	"time"
	"unicode"
)

// Finding is one line of the doctor protocol: `LEVEL name - detail`, LEVEL
// padded to four (tools/doctor/internal/report is the reader).
type Finding struct {
	Level  string
	Name   string
	Detail string
}

func (f Finding) String() string {
	return fmt.Sprintf("%-4s %s - %s", f.Level, clean(f.Name), clean(f.Detail))
}

// clean drops what does not print: the name of a scanned file must not forge a
// second line or steer the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return ' '
		}
		return r
	}, s)
}

// Report writes the findings and returns the exit code: 0 for OK and INFO, 1
// when a WARN remains, 2 for ERR.
func Report(out io.Writer, findings []Finding) int {
	code := 0
	for _, f := range findings {
		if _, err := fmt.Fprintln(out, f.String()); err != nil {
			return 2
		}
		switch f.Level {
		case "WARN":
			code = max(code, 1)
		case "ERR":
			code = 2
		}
	}
	return code
}

// Hit is an indicator found in the file at Path.
type Hit struct {
	Path  string
	Match Match
}

// Unread is a file or a folder that could not be read.
type Unread struct{ Path, Reason string }

// Scan is what reading one machine's skills gave. Paths are slash paths.
type Scan struct {
	Files  []string // every file read that belongs to a skill
	Hits   []Hit
	Unread []Unread // parts of a skill, and records of where skills are
	// Unsearched are folders that might hold a skill and could not be read.
	Unsearched []Unread
	Blobs      map[string][]string // file path to its BlobIDs, when they were asked for
}

// SkillDirs returns the folders that hold a SKILL.md, read or not, sorted.
func (s Scan) SkillDirs() []string {
	dirs := map[string]bool{}
	add := func(file string) {
		if IsSkillFile(path.Base(file)) {
			dirs[path.Dir(file)] = true
		}
	}
	for _, f := range s.Files {
		add(f)
	}
	for _, u := range s.Unread {
		add(u.Path)
	}
	return slices.Sorted(maps.Keys(dirs))
}

// IsSkillFile says whether a file of this name makes its folder a skill. Case
// is ignored, as the file systems of macOS and Windows do.
func IsSkillFile(name string) bool { return strings.EqualFold(name, "SKILL.md") }

// maxListed is how many items one line names before it only counts the rest.
const maxListed = 5

func listUnread(items []Unread) string {
	lines := make([]string, len(items))
	for n, u := range items {
		lines[n] = u.Path + ": " + u.Reason
	}
	return list(lines)
}

func list(items []string) string {
	if len(items) <= maxListed {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(items[:maxListed], ", "), len(items)-maxListed)
}

// RecordFindings says which incidents this binary knows and whether each
// record is still inside its review date.
func RecordFindings(incidents []Incident, now time.Time) []Finding {
	var out []Finding
	for _, i := range incidents {
		if i.Overdue(now) {
			out = append(out, Finding{"WARN", "skills-incident", fmt.Sprintf("%s: the record was due for review on %s; read %s again and update the record", i.ID, i.ReviewAfter, i.Source)})
			continue
		}
		out = append(out, Finding{"OK", "skills-incident", fmt.Sprintf("%s: %s (reviewed %s, next review by %s; %s)", i.ID, i.Title, i.ReviewedAt, i.ReviewAfter, i.Source)})
	}
	return out
}

// ScanFindings reports the indicators in the files of one machine: one WARN
// for each skill and incident.
func ScanFindings(where string, s Scan, incidents []Incident) []Finding {
	var out []Finding
	if len(s.Unread) > 0 {
		out = append(out, Finding{"WARN", "skills-unread", fmt.Sprintf("%s: %d item(s) not read, so not checked: %s", where, len(s.Unread), listUnread(s.Unread))})
	}
	if len(s.Unsearched) > 0 {
		out = append(out, Finding{"INFO", "skills-unsearched", fmt.Sprintf("%s: %d folder(s) that could not be read were not searched for skills: %s", where, len(s.Unsearched), listUnread(s.Unsearched))})
	}
	dirs := s.SkillDirs()
	if len(dirs) == 0 && len(s.Hits) == 0 {
		return append(out, Finding{"INFO", "skills-scan", where + ": no skill folder found, so nothing was checked"})
	}
	type group struct{ dir, incident string }
	found := map[group][]string{}
	for _, h := range s.Hits {
		g := group{cmp.Or(skillOf(h.Path, dirs), path.Dir(h.Path)), h.Match.Incident}
		found[g] = append(found[g], strings.TrimPrefix(h.Path, g.dir+"/")+" ("+h.Match.What+")")
	}
	if len(found) == 0 {
		return append(out, Finding{"OK", "skills-scan", fmt.Sprintf("%s: %d skill folders, %d files: no indicator of the incidents above", where, len(dirs), len(s.Files))})
	}
	advice := map[string]string{}
	for _, i := range incidents {
		advice[i.ID] = i.Advice
	}
	groups := slices.SortedFunc(maps.Keys(found), func(a, b group) int {
		return strings.Compare(a.dir+"\x00"+a.incident, b.dir+"\x00"+b.incident)
	})
	for _, g := range groups {
		what := slices.Compact(slices.Sorted(slices.Values(found[g])))
		out = append(out, Finding{"WARN", "skills-indicator", fmt.Sprintf("%s: %s: matches %s: %s. If it is the malicious skill and not a text about it: %s", where, g.dir, g.incident, list(what), advice[g.incident])})
	}
	return out
}

// Inside says whether p is in one of the skill folders, which are sorted.
func Inside(p string, dirs []string) bool { return skillOf(p, dirs) != "" }

// skillOf returns the innermost skill folder that holds p, or "".
func skillOf(p string, dirs []string) string {
	for d := path.Dir(p); ; d = path.Dir(d) {
		if _, ok := slices.BinarySearch(dirs, d); ok {
			return d
		}
		if d == path.Dir(d) {
			return ""
		}
	}
}

// SourceFindings compares where each skill that one machine records came from
// with where the malicious ones were published.
func SourceFindings(where string, entries []LockEntry, x Indicators) []Finding {
	if len(entries) == 0 {
		return []Finding{{"INFO", "skills-source", where + ": no lock file of the skills CLI records a skill, so no source was checked"}}
	}
	var out []Finding
	sources := map[string]bool{}
	for _, e := range entries {
		sources[e.Source] = true
		if m := append(x.MatchSource(e.Source), x.MatchSource(e.SourceURL)...); len(m) > 0 {
			out = append(out, Finding{"WARN", "skills-source", fmt.Sprintf("%s: %s records %s from a malicious publisher (%s: %s); remove the skill and its entry", where, e.Lock, e.Name, m[0].Incident, m[0].What)})
		}
	}
	if len(out) == 0 {
		out = append(out, Finding{"OK", "skills-source", fmt.Sprintf("%s: %d recorded skills from %d sources: none is a known malicious publisher", where, len(entries), len(sources))})
	}
	return out
}

// UpstreamFindings compares each installed skill with the history of the
// repository its lock entry names. published holds the object ids of each
// repository, failed the reason for each one that could not be read. links is
// what InstalledDir takes.
func UpstreamFindings(home string, entries []LockEntry, s Scan, links map[string]string, published map[string]map[string]bool, failed map[string]string) []Finding {
	dirs := s.SkillDirs()
	claims := map[string][]LockEntry{}
	absent := 0
	for _, e := range entries {
		if dir := InstalledDir(e, home, dirs, links); dir != "" {
			claims[dir] = append(claims[dir], e)
		} else {
			absent++
		}
	}

	const partly = "a part could not be read, so the files that match say nothing about the rest"
	var out []Finding
	same, files := 0, 0
	unverified := map[string][]string{}
	for _, dir := range slices.Sorted(maps.Keys(claims)) {
		var repos []map[string]bool
		var names []string
		reason := ""
		for _, e := range claims[dir] {
			repo := e.Repository()
			switch {
			case repo == "":
				reason = "the source is not a GitHub repository"
			case published[repo] == nil:
				reason = repo + " could not be read: " + failed[repo]
			default:
				repos, names = append(repos, published[repo]), append(names, repo)
			}
		}
		if len(repos) == 0 {
			unverified[reason] = append(unverified[reason], dir)
			continue
		}
		installed := map[string][]string{}
		for f, ids := range s.Blobs {
			if name, ok := strings.CutPrefix(f, dir+"/"); ok {
				installed[name] = ids
			}
		}
		if changed := Unpublished(installed, repos); len(changed) > 0 {
			out = append(out, Finding{"WARN", "skills-upstream", fmt.Sprintf("%s: %d of %d files are in no commit of %s: %s. Changed after the install, or not from there: compare them", dir, len(changed), len(installed), list(names), list(changed))})
			continue
		}
		if slices.ContainsFunc(s.Unread, func(u Unread) bool { return strings.HasPrefix(u.Path, dir+"/") }) {
			unverified[partly] = append(unverified[partly], dir)
			continue
		}
		same, files = same+1, files+len(installed)
	}
	for _, reason := range slices.Sorted(maps.Keys(unverified)) {
		out = append(out, Finding{"WARN", "skills-upstream", fmt.Sprintf("%d skill(s) unverified: %s: %s", len(unverified[reason]), reason, list(unverified[reason]))})
	}
	if same > 0 {
		out = append(out, Finding{"OK", "skills-upstream", fmt.Sprintf("%d installed skills (%d files) are what their recorded repositories published", same, files)})
	}
	if absent > 0 {
		out = append(out, Finding{"INFO", "skills-upstream", fmt.Sprintf("%d recorded skills are not installed where their lock file puts them, so they were not compared", absent)})
	}
	var own []string
	for _, dir := range dirs {
		if path.Dir(dir) == path.Join(home, ".agents/skills") && claims[dir] == nil {
			own = append(own, dir)
		}
	}
	if len(own) > 0 {
		out = append(out, Finding{"INFO", "skills-unrecorded", fmt.Sprintf("%d skill(s) without a lock entry, so with nothing to compare them with; read them yourself if you do not know them: %s", len(own), strings.Join(own, ", "))})
	}
	return out
}
