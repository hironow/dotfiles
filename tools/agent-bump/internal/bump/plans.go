package bump

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// CheckInstallRoot prevents installers from linking live agent homes into a temporary worktree.
func CheckInstallRoot(linked bool) error {
	if linked {
		return errors.New("run a bump from the main checkout, not a linked worktree")
	}
	return nil
}

// Result says what a bump did.
type Result struct {
	Item     Item
	From, To string
	Changed  []string // declaration files rewritten
}

// Row is one line of the version table.
type Row struct {
	Kind            Kind
	Name            string
	Current, Latest string
	Newer           bool   // a newer version than the declared one exists
	Note            string // why Latest is missing
}

// TreeEntry is one path in a repository tree.
type TreeEntry struct {
	Path string
	Dir  bool
	SHA  string
}

func Shown(v string) string {
	if v == "" {
		return "unpinned"
	}
	return v
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// UpdateMode selects the recovery contract as well as the update procedure.
type UpdateMode int

const (
	InstallWithRollback UpdateMode = iota
	AdvanceUpstreamHead            // The skills installer cannot reinstall the previous hash.
)

func ModeFor(k Kind) UpdateMode {
	if k == Skill {
		return AdvanceUpstreamHead
	}
	return InstallWithRollback
}

type Preview struct {
	From, To string
	Paths    []string
	Noop     bool
}

func PlanPreview(it Item, version string) (Preview, error) {
	if err := CheckVersion(it, version); err != nil {
		return Preview{}, err
	}
	t := TargetFor(it, version, "<latest>")
	p := Preview{From: Shown(it.Current), To: Shown(t.Version)}
	if it.Kind == Skill {
		p.To = "upstream HEAD"
		p.Paths = []string{SkillLock}
		return p, nil
	}
	if AlreadyAt(it, t) {
		p.Noop = true
		return p, nil
	}
	edits, err := Edits(it, t)
	p.Paths = editPaths(edits)
	return p, err
}

func CheckVersion(it Item, version string) error {
	if it.Kind == Skill && version != "" {
		return ErrSkillVersion
	}
	return nil
}
func AlreadyAt(it Item, t Target) bool { return it.Kind != PiPackage && it.Current == t.Version }
func editPaths(edits []Edit) []string {
	var paths []string
	for _, e := range edits {
		if !slices.Contains(paths, e.Path) {
			paths = append(paths, e.Path)
		}
	}
	return paths
}

func PlanBump(it Item, t Target, files map[string]string) (Result, map[string]string, error) {
	res := CurrentResult(it, t)
	edits, err := Edits(it, t)
	if err != nil {
		return Result{}, nil, err
	}
	out, err := Apply(files, edits)
	if err != nil {
		return Result{}, nil, err
	}
	res.Changed = editPaths(edits)
	return res, out, nil
}

func SkillResult(it, now Item) Result {
	res := Result{Item: it, From: short(it.Current), To: short(now.Current)}
	if now.Current != it.Current {
		res.Changed = []string{SkillLock}
	}
	return res
}

func CurrentResult(it Item, t Target) Result {
	return Result{Item: it, From: Shown(it.Current), To: Shown(t.Version)}
}

func (r Result) AlreadyCurrent() bool { return len(r.Changed) == 0 && r.Item.Kind != PiPackage }
func (r Row) TableMark() (string, bool) {
	if r.Note != "" {
		return r.Note, false
	}
	if r.Newer {
		return "newer available", false
	}
	return "", r.Kind == Skill
}

func VersionRow(it Item, latest, note string, lookupOK bool) Row {
	r := Row{Kind: it.Kind, Name: it.Name, Current: it.Current, Latest: latest, Note: note, Newer: lookupOK && latest != it.Current}
	if it.Kind == PiPackage && it.Current == "" {
		r.Current = "unpinned"
		r.Newer = false
	}
	return r
}

func SkillRow(it Item, sha string, found bool, note string) Row {
	r := Row{Kind: it.Kind, Name: it.Name, Current: short(it.Current), Latest: short(sha), Note: note}
	switch {
	case note != "":
	case !found:
		r.Note = "not found upstream"
	case len(it.Current) != 40:
		r.Note = "declared hash is not a git tree SHA"
	default:
		r.Newer = sha != it.Current
	}
	return r
}
func KeepOnRollback(observed, written string) bool { return observed != written }
func ReinstallAfterRollback(kept, restored []string) (bool, error) {
	if len(kept) > 0 {
		back := "nothing else"
		if len(restored) > 0 {
			back = strings.Join(restored, ", ")
		}
		return false, fmt.Errorf("kept %s: it changed while the bump ran; restored %s; nothing reinstalled, so check the declarations and run the installer", strings.Join(kept, ", "), back)
	}
	return len(restored) > 0, nil
}
