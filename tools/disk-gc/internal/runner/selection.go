package runner

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
)

// Kind tells what a name in a folder is.
type Kind int

const (
	File Kind = iota
	Folder
	Link
)

// Entry is a name in a folder.
type Entry struct {
	Name string
	Kind Kind
	// Changed is when it was last written. For a workspace it is when a job
	// last used it, as far as the folder tells. The zero time says that nobody
	// can tell.
	Changed time.Time
}

// Folders names the folders among the entries.
func Folders(entries []Entry) []string {
	var names []string
	for _, e := range entries {
		if e.Kind == Folder {
			names = append(names, e.Name)
		}
	}
	return names
}

// workspaceName returns the name if a repository can have it, or "".
func workspaceName(name string) string {
	switch name {
	case "", ".", "..", "/", "_actions", "_diag", "_PipelineMapping", "_temp", "_tool", "_update", cleanup.Trash:
		return ""
	default:
		return name
	}
}

// ColdWorkspaces picks the workspaces that no job used during the retention.
// The folders of the runner itself, and those in use, are not among them.
func ColdWorkspaces(found []Entry, inUse []string, now time.Time, retention time.Duration) []string {
	var cold []string
	for _, w := range found {
		old := !w.Changed.IsZero() && w.Changed.Before(now.Add(-retention))
		if old && w.Kind == Folder && workspaceName(w.Name) != "" && !slices.Contains(inUse, w.Name) {
			cold = append(cold, w.Name)
		}
	}
	return cold
}

// SupersededVersions picks the versions of one tool that no workflow asks for
// any more. A workflow names a series such as 1.25, and setup-* takes its
// newest patch. So the newest patch of each of the newest series stays.
func SupersededVersions(versions []string, keepSeries int) []string {
	newest := map[string]string{}
	var all []string
	for _, v := range versions {
		s := series(v)
		current, known := newest[s]
		if !known {
			all = append(all, s)
		}
		if !known || compareVersions(v, current) > 0 {
			newest[s] = v
		}
	}
	slices.SortFunc(all, compareVersions)
	for _, dropped := range all[:max(0, len(all)-keepSeries)] {
		delete(newest, dropped)
	}
	var superseded []string
	for _, v := range versions {
		if newest[series(v)] != v {
			superseded = append(superseded, v)
		}
	}
	return superseded
}

// series is 1.25 for 1.25.11. A name with fewer parts is its own series.
func series(version string) string {
	if strings.Count(version, ".") < 2 {
		return version
	}
	return version[:strings.LastIndexByte(version, '.')]
}

// compareVersions orders names as `sort -V` does: numbers by value, "~" before
// the end of the name, and letters before other signs.
func compareVersions(a, b string) int {
	x, y := a, b
	for x != "" || y != "" {
		var signsX, signsY, numberX, numberY string
		signsX, x = split(x, false)
		signsY, y = split(y, false)
		for i := range max(len(signsX), len(signsY)) {
			if order := cmp.Compare(weight(signsX, i), weight(signsY, i)); order != 0 {
				return order
			}
		}
		numberX, x = split(x, true)
		numberY, y = split(y, true)
		numberX, numberY = strings.TrimLeft(numberX, "0"), strings.TrimLeft(numberY, "0")
		if order := cmp.Or(cmp.Compare(len(numberX), len(numberY)), strings.Compare(numberX, numberY)); order != 0 {
			return order
		}
	}
	return strings.Compare(a, b)
}

// split cuts off the leading digits, or what comes before the first digit.
func split(text string, digits bool) (head, rest string) {
	end := strings.IndexFunc(text, func(r rune) bool { return isDigit(r) != digits })
	if end < 0 {
		return text, ""
	}
	return text[:end], text[end:]
}

func isDigit(r rune) bool { return '0' <= r && r <= '9' }

// weight orders one sign. The end of the signs, where a number or the end of
// the name follows, weighs 0.
func weight(signs string, i int) int {
	if i >= len(signs) {
		return 0
	}
	switch c := signs[i]; {
	case c == '~':
		return -1
	case 'A' <= c && c <= 'Z' || 'a' <= c && c <= 'z':
		return int(c)
	default:
		return int(c) + 256
	}
}

// replacedLongAgo says whether something that an update of the runner left is
// a day old. The runner first unpacks an update and then moves its links.
func replacedLongAgo(changed, now time.Time) bool {
	return changed.Before(now.Add(-24 * time.Hour))
}

// StagedUpdate picks the folder in the work folder that the runner unpacks an
// update in. The links are those of SupersededRunner.
func StagedUpdate(work []Entry, current []string, now time.Time) []string {
	if slices.Contains(current, "") {
		return nil
	}
	for _, e := range work {
		if e.Name == "_update" && e.Kind == Folder && replacedLongAgo(e.Changed, now) {
			return []string{e.Name}
		}
	}
	return nil
}

// SupersededRunner picks what updates of the runner left in its folder. The
// current versions are the targets of the links bin and externals. One is "" when
// there is no such link: then nobody knows which folder the runner lives in, so
// no folder goes. The archive that the installer unpacked is no part of the
// runner, so it goes either way.
func SupersededRunner(entries []Entry, current []string, now time.Time) (folders, archives []string) {
	known := !slices.Contains(current, "")
	for _, e := range entries {
		version := strings.HasPrefix(e.Name, "bin.") || strings.HasPrefix(e.Name, "externals.")
		// The installer of Unix leaves a .tar.gz, that of Windows a .zip.
		archive := strings.HasPrefix(e.Name, "actions-runner-") &&
			(strings.HasSuffix(e.Name, ".tar.gz") || strings.HasSuffix(e.Name, ".zip"))
		switch {
		case !replacedLongAgo(e.Changed, now):
		case version && known && e.Kind == Folder && !slices.Contains(current, e.Name):
			folders = append(folders, e.Name)
		case archive && e.Kind == File:
			archives = append(archives, e.Name)
		}
	}
	return folders, archives
}

// OldLogs picks the logs that are older than their age.
func OldLogs(logs []Entry, now time.Time, age time.Duration) []string {
	var old []string
	for _, l := range logs {
		if l.Kind == File && l.Changed.Before(now.Add(-age)) {
			old = append(old, l.Name)
		}
	}
	return old
}
