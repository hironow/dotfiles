// Package switchjournal is the rule of one switch: the change of a home's
// stable link, registration and uninstall mark from their old values to
// their new ones. It holds the journal's text, and what to do next from what
// is there now, so that a switch cut anywhere ends in the old home or the
// new one.
package switchjournal

import (
	"encoding/base64"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-json/jsontext"
	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/binarypath"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
)

// Kind is what a switch is for.
type Kind string

const (
	Register   Kind = "register"
	Install    Kind = "install"
	Unregister Kind = "unregister"
)

// Stage is one step of a switch, named before it is taken.
type Stage string

const (
	Link   Stage = "link"
	File   Stage = "file"
	Mark   Stage = "mark"
	Verify Stage = "verify"

	RestoreMark Stage = "restore-mark"
	RestoreFile Stage = "restore-file"
	RestoreLink Stage = "restore-link"
	// Abandon leaves the file, which someone changed, and restores the link.
	Abandon Stage = "abandon"
)

// forward are the stages of a switch, and none for a kind that is not known.
// The link comes before the file, so a registration never names a link that
// names no release.
func forward(kind Kind) []Stage {
	switch kind {
	case Register:
		return []Stage{Link, File, Verify}
	case Install:
		return []Stage{Link, File, Mark, Verify}
	case Unregister:
		return []Stage{File, Mark, Verify}
	}
	return nil
}

// restore is the way back.
func restore(kind Kind) []Stage {
	switch kind {
	case Register:
		return []Stage{RestoreFile, RestoreLink}
	case Install:
		return []Stage{RestoreMark, RestoreFile, RestoreLink}
	case Unregister:
		return []Stage{RestoreMark, RestoreFile}
	}
	return nil
}

// Journal is a switch that has begun: what every part was, and what it
// becomes. Only Stage changes after the first write.
type Journal struct {
	Home    string
	Kind    Kind
	Stage   Stage
	Release *Release    // nil when the switch gives no release
	Link    *LinkChange // nil when the link stays as it is
	File    FileChange
	Mark    MarkChange
}

// Release is the release a switch gives.
type Release struct{ Path, ID, SHA256 string }

// Check says how the release that a link names is not this one.
func (r Release) Check(linked Release) error {
	switch {
	case linked.Path != r.Path:
		return fmt.Errorf("the link names %s, expected %s", linked.Path, r.Path)
	case linked.SHA256 != r.SHA256:
		return fmt.Errorf("%s changed: its SHA-256 is %s, expected %s", r.Path, linked.SHA256, r.SHA256)
	}
	return nil
}

// LinkChange is the stable link's target. Old is empty when there was none.
type LinkChange struct{ Path, Old, New string }

// FileChange is the registration file. Old is nil when there was none.
type FileChange struct {
	Path     string
	Old, New []byte
}

// MarkChange is the uninstall mark: whether it is there.
type MarkChange struct {
	Path     string
	Old, New bool
}

// Place is where the wiring of this machine's homes is.
type Place struct {
	OS     string // windows, or a POSIX one
	Binary string // a release binary's file name
	Data   string // the directory of the releases and the links
	State  string // the directory of the journals, the marks and the lock
}

func (p Place) join(parts ...string) string {
	if p.OS == "windows" {
		return strings.Join(parts, `\`)
	}
	return strings.Join(parts, "/")
}

// File is a file in a directory.
func (p Place) File(directory, name string) string { return p.join(directory, name) }

// Release is the directory of a release.
func (p Place) Release(id string) string { return p.join(p.Data, "releases", id) }

// Link is a home's stable link.
func (p Place) Link(home string) string { return p.join(p.Data, "current", home, p.Binary) }

// Mark is a home's uninstall mark.
func (p Place) Mark(home string) string { return p.join(p.State, "uninstalled", home) }

// Journal is a home's journal.
func (p Place) Journal(home string) string { return p.join(p.State, "switch-"+home+".json") }

func (p Place) absolute(path string) bool {
	if strings.ContainsRune(path, 0) {
		return false
	}
	if p.OS == "windows" {
		return binarypath.OnDrive(path)
	}
	return strings.HasPrefix(path, "/")
}

// parent splits a path into its directory's name and its own.
func (p Place) parent(path string) (directory, name string) {
	if p.OS == "windows" {
		path = strings.ReplaceAll(path, `\`, "/")
	}
	parts := strings.Split(path, "/")
	return parts[max(len(parts)-2, 0)], parts[len(parts)-1]
}

// HomeOf is the home a journal's file name names, or "" for another file.
func HomeOf(name string) string {
	found := regexp.MustCompile(`^switch-(.*)\.json$`).FindStringSubmatch(name)
	if found == nil {
		return ""
	}
	return found[1]
}

// Bytes is the journal's text, format version 1. scripts/agent_hook_wiring.py
// writes and reads the same.
func (j Journal) Bytes() []byte {
	type release struct {
		Path   string `json:"path"`
		ID     string `json:"id"`
		SHA256 string `json:"sha256"`
	}
	type link struct {
		Path string  `json:"path"`
		Old  *string `json:"old"`
		New  string  `json:"new"`
	}
	type file struct {
		Path string  `json:"path"`
		Old  *string `json:"old"`
		New  string  `json:"new"`
	}
	type mark struct {
		Path string `json:"path"`
		Old  bool   `json:"old"`
		New  bool   `json:"new"`
	}
	document := struct {
		Version int      `json:"version"`
		Home    string   `json:"home"`
		Kind    Kind     `json:"kind"`
		Stage   Stage    `json:"stage"`
		Release *release `json:"release"`
		Link    *link    `json:"link"`
		File    file     `json:"file"`
		Mark    mark     `json:"mark"`
		Trust   *string  `json:"trust"`
	}{
		Version: 1, Home: j.Home, Kind: j.Kind, Stage: j.Stage,
		File: file{j.File.Path, nil, base64.StdEncoding.EncodeToString(j.File.New)},
		Mark: mark(j.Mark),
	}
	if j.File.Old != nil {
		old := base64.StdEncoding.EncodeToString(j.File.Old)
		document.File.Old = &old
	}
	if j.Release != nil {
		document.Release = &release{j.Release.Path, j.Release.ID, j.Release.SHA256}
	}
	if j.Link != nil {
		document.Link = &link{j.Link.Path, nil, j.Link.New}
		if j.Link.Old != "" {
			document.Link.Old = &j.Link.Old
		}
	}
	text, err := json.Marshal(document)
	if err != nil {
		panic(fmt.Sprintf("switchjournal: %v", err)) // strings and booleans only
	}
	return append(text, '\n')
}

// Parse reads the journal of a home. It refuses whatever Bytes would not
// have written for this home in this place: a person then has to look.
func Parse(raw []byte, home string, at Place) (Journal, error) {
	r := reader{at: at}
	document := r.object(raw, "journal", "version", "home", "kind", "stage", "release", "link", "file", "mark", "trust")
	journal := Journal{
		Home:  r.text(document["home"], "home"),
		Kind:  Kind(r.text(document["kind"], "kind")),
		Stage: Stage(r.text(document["stage"], "stage")),
	}
	r.check(string(document["version"]) == "1", "unknown journal version")
	r.check(string(document["trust"]) == "null", "trust must be null")
	r.check(journal.Home == home, "the journal is not this home's")
	r.check(slices.Contains(homes(), journal.Home), "unknown journal home")
	r.check(forward(journal.Kind) != nil, "unknown journal kind")
	r.check(slices.Contains(slices.Concat(forward(journal.Kind), restore(journal.Kind), []Stage{Abandon}), journal.Stage), "unknown journal stage for kind")
	if journal.Kind == Unregister {
		r.check(string(document["release"]) == "null" && string(document["link"]) == "null", "unregister must have null release and link")
	} else {
		journal.Release = r.release(document["release"])
		journal.Link = r.link(document["link"], journal.Release)
	}
	journal.File = r.file(document["file"])
	journal.Mark = r.mark(document["mark"])
	r.check(journal.Link == nil || journal.Link.Path == at.Link(home), "link.path is not this home's link")
	r.check(journal.Mark.Path == at.Mark(home), "mark.path is not this home's mark")
	if r.err != nil {
		return Journal{}, r.err
	}
	return journal, nil
}

// homes are the keys sync knows (HOMES in scripts/agent_hook_wiring.py).
func homes() []string { return []string{"claude", "work-a", "work-b", "work-c", "work-d", "codex"} }

// reader keeps the first thing that is wrong.
type reader struct {
	at  Place
	err error
}

func (r *reader) check(holds bool, problem string) {
	if !holds && r.err == nil {
		r.err = errors.New(problem)
	}
}

// object reads an object that has exactly these members.
func (r *reader) object(text []byte, name string, fields ...string) map[string]jsontext.Value {
	var members map[string]jsontext.Value
	err := json.Unmarshal(text, &members)
	r.check(err == nil && slices.Equal(slices.Sorted(maps.Keys(members)), slices.Sorted(slices.Values(fields))),
		name+": expected fields "+strings.Join(fields, " "))
	return members
}

func (r *reader) text(value jsontext.Value, name string) string {
	text, err := jsontext.AppendUnquote(nil, value)
	r.check(err == nil, name+": expected a string")
	return string(text)
}

// optional is a text, or "" for null.
func (r *reader) optional(value jsontext.Value, name string) string {
	if string(value) == "null" {
		return ""
	}
	text := r.text(value, name)
	r.check(text != "" && !strings.ContainsRune(text, 0), name+": expected a target or null")
	return text
}

func (r *reader) flag(value jsontext.Value, name string) bool {
	r.check(string(value) == "true" || string(value) == "false", name+": expected true or false")
	return string(value) == "true"
}

func (r *reader) path(value jsontext.Value, name string) string {
	path := r.text(value, name)
	r.check(r.at.absolute(path), name+": expected an absolute path")
	return path
}

func (r *reader) release(text jsontext.Value) *Release {
	value := r.object(text, "release", "path", "id", "sha256")
	release := Release{
		Path:   r.path(value["path"], "release.path"),
		ID:     r.text(value["id"], "release.id"),
		SHA256: r.text(value["sha256"], "release.sha256"),
	}
	r.check(regexp.MustCompile(`^[0-9a-f]{16}$`).MatchString(release.ID), "release.id: expected 16 lowercase hex digits")
	r.check(regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(release.SHA256), "release.sha256: expected 64 lowercase hex digits")
	directory, name := r.at.parent(release.Path)
	r.check(name == r.at.Binary && directory == release.ID, "release.path does not match release.id")
	return &release
}

func (r *reader) link(text jsontext.Value, release *Release) *LinkChange {
	if string(text) == "null" {
		return nil
	}
	value := r.object(text, "link", "path", "old", "new")
	link := LinkChange{
		Path: r.path(value["path"], "link.path"),
		Old:  r.optional(value["old"], "link.old"),
		New:  r.path(value["new"], "link.new"),
	}
	r.check(link.New == release.Path, "link.new differs from release.path")
	return &link
}

func (r *reader) file(text jsontext.Value) FileChange {
	value := r.object(text, "file", "path", "old", "new")
	file := FileChange{Path: r.path(value["path"], "file.path"), New: r.content(value["new"], "file.new")}
	if string(value["old"]) != "null" {
		file.Old = r.content(value["old"], "file.old")
	}
	return file
}

// content reads the bytes of a registration file.
func (r *reader) content(value jsontext.Value, name string) []byte {
	text := r.text(value, name)
	raw, err := base64.StdEncoding.Strict().DecodeString(text)
	// The decoder skips line ends, and Bytes writes none.
	r.check(err == nil && !strings.ContainsAny(text, "\r\n"), name+": expected base64 bytes")
	_, err = registrationfile.Parse(raw)
	r.check(err == nil, fmt.Sprintf("%s: %v", name, err))
	return raw
}

func (r *reader) mark(text jsontext.Value) MarkChange {
	value := r.object(text, "mark", "path", "old", "new")
	return MarkChange{
		Path: r.path(value["path"], "mark.path"),
		Old:  r.flag(value["old"], "mark.old"),
		New:  r.flag(value["new"], "mark.new"),
	}
}
