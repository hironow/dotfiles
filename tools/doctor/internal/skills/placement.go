package skills

import (
	"cmp"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/goccy/go-json"
)

// The files the placement keeps in a home's skills folder.
const (
	RecordFile = ".skills-lock-state.json"
	LockFile   = ".skills-lock.lock"
)

const probeMark = ".skills-lock-probe-"

// ProbeName is the name a run tries a link under, new every time.
func ProbeName(token string) string { return probeMark + token }

// Scrap says whether what stands at a name in a home is what a killed run
// leaves there and no record names: the link it tried, or a draft of the
// record. It knows them by the exact shape of the name and by their kind.
func Scrap(name string, kind Kind) bool {
	if token, probe := strings.CutPrefix(name, probeMark); probe {
		return kind == Link && swapToken{digits: token}.random()
	}
	digits, ofRecord := strings.CutPrefix(name, RecordFile+".")
	digits, draft := strings.CutSuffix(digits, ".new")
	return kind == File && ofRecord && draft && digits != "" && strings.Trim(digits, "0123456789") == ""
}

const modeCopy = "copy"

// Entry is one skill in a home's placement record: the mark of the copy this
// tool put there, and, while a swap is under way, the two names it uses and
// the mark of what it puts there next (glossary/: placementRecord, nextMark,
// swapNames).
type Entry struct {
	Mode        string `json:"mode,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	Next        string `json:"next,omitempty"`
	Tmp         string `json:"tmp,omitempty"`
	Backup      string `json:"backup,omitempty"`
}

// PlacementRecord is a home's record, by skill.
type PlacementRecord map[string]Entry

// ParsePlacementRecord reads a home's record; no file is an empty record. A
// record that names anything but this tool's own names is refused as a
// whole: what it names is renamed and removed.
func ParsePlacementRecord(raw []byte) (PlacementRecord, error) {
	record := PlacementRecord{}
	if len(raw) == 0 {
		return record, nil
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		return nil, err
	}
	if record == nil {
		return nil, errors.New("it is not a table")
	}
	for skill, entry := range record {
		if !folderName(skill) || !names(entry.Tmp, skill, "tmp") || !names(entry.Backup, skill, "old") {
			return nil, fmt.Errorf("the entry of %q names something else", skill)
		}
	}
	return record, nil
}

// names says whether name is this skill's swap name of that kind, or none.
func names(name, skill, kind string) bool {
	of, token, found := cutSwapName(name)
	return name == "" || (found && of == skill && token.random() && token.kind == kind)
}

// Render writes the record as it is kept in the home. An empty record has no
// file.
func (r PlacementRecord) Render() ([]byte, error) {
	if len(r) == 0 {
		return nil, nil
	}
	raw, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// Says whether the record has exactly this entry for a skill.
func (r PlacementRecord) Says(skill string, entry Entry) bool { return r[skill] == entry }

// With is the record with one entry changed. An entry that says nothing is
// dropped.
func (r PlacementRecord) With(skill string, entry Entry) PlacementRecord {
	changed := PlacementRecord{}
	for name, kept := range r {
		changed[name] = kept
	}
	if entry == (Entry{}) {
		delete(changed, skill)
	} else {
		changed[skill] = entry
	}
	return changed
}

// Interrupted lists the skills whose last swap did not end, sorted. It reads
// the record and not the declaration, so it finds a skill that has left the
// declaration as well.
func (r PlacementRecord) Interrupted() []string {
	var interrupted []string
	for skill, entry := range r {
		if entry.Next != "" || entry.Tmp != "" || entry.Backup != "" {
			interrupted = append(interrupted, skill)
		}
	}
	slices.Sort(interrupted)
	return interrupted
}

const swapMark = ".skills-lock-"

// swapToken is what follows the mark in a swap name. Python made names with
// a kind alone; they name nothing here, but to a person they look like a
// leftover.
type swapToken struct{ digits, kind string }

func cutSwapName(name string) (skill string, token swapToken, found bool) {
	at := strings.LastIndex(name, swapMark)
	if at < 2 || name[0] != '.' {
		return "", swapToken{}, false
	}
	token.digits, token.kind, found = strings.Cut(name[at+len(swapMark):], ".")
	if !found {
		token.digits, token.kind = "", token.digits
	}
	return name[1:at], token, token.kind == "tmp" || token.kind == "old"
}

// random says whether the name is one that this tool makes.
func (t swapToken) random() bool {
	return len(t.digits) == 16 && strings.Trim(t.digits, "0123456789abcdef") == ""
}

// SwapNames are the two names of one swap. The token is new for every swap,
// so that a file a person put there is never taken for ours.
func SwapNames(skill, token string) (tmp, backup string) {
	base := "." + skill + swapMark + token
	return base + ".tmp", base + ".old"
}

// Unlisted lists the names that look like an unfinished swap but that no
// entry names. They may be a person's: they are reported and never touched.
func (r PlacementRecord) Unlisted(present []string) []string {
	var unlisted []string
	for _, name := range present {
		_, token, found := cutSwapName(name)
		if !found || (token.digits != "" && !token.random()) {
			continue
		}
		listed := false
		for _, entry := range r {
			listed = listed || name == entry.Tmp || name == entry.Backup
		}
		if !listed {
			unlisted = append(unlisted, name)
		}
	}
	return unlisted
}

// Leftovers says what stands at the three names of an interrupted swap.
type Leftovers struct{ Name, Tmp, Backup Kind }

// Repair is what to do with the leftovers of an interrupted swap.
type Repair struct{ DropTmp, Restore, DropBackup bool }

// RepairOf decides it. An empty name with a backup means the swap stopped
// between its two renames: the backup goes back. With something at the name
// the swap had put the new one there, and the backup is done with. What is
// under the temporary name never reached the skill's own name. A name that
// the entry does not hold stands for nothing: it would be the whole folder.
func (e Entry) RepairOf(seen Leftovers) Repair {
	backup := e.Backup != "" && seen.Backup.Stands()
	return Repair{
		DropTmp:    e.Tmp != "" && seen.Tmp.Stands(),
		Restore:    backup && !seen.Name.Stands(),
		DropBackup: backup && seen.Name.Stands(),
	}
}

// Settled is the entry after the repair, given the mark of what is at the
// skill's name now. If that is what the swap was about to put there, the
// swap had put it there, and it is this tool's copy.
func (e Entry) Settled(present string) Entry {
	if e.Next != "" && present == e.Next {
		return Entry{Mode: modeCopy, Fingerprint: e.Next}
	}
	return Entry{Mode: e.Mode, Fingerprint: e.Fingerprint}
}

// Named is the entry before the swap makes anything: the two names it uses.
// The mark of what this tool put there before stays as it is. Writing the
// mark of what is there now would turn a person's edit into this tool's copy
// if the swap stopped here.
func (e Entry) Named(tmp, backup string) Entry {
	e.Tmp, e.Backup = tmp, backup
	return e
}

// Ready is the entry before the first rename: the mark of what the temporary
// name holds. It is taken from that copy, not from the store, which may have
// changed meanwhile.
func (e Entry) Ready(next string) Entry {
	e.Next = next
	return e
}

// Swapped is the entry after the swap. A link needs no entry: it always
// shows the store.
func (e Entry) Swapped() Entry {
	if e.Next == "" {
		return Entry{}
	}
	return Entry{Mode: modeCopy, Fingerprint: e.Next}
}

// Kind is what stands at a name.
type Kind int

const (
	Nothing Kind = iota
	Link
	Folder
	File
)

// Stands says whether anything is there.
func (k Kind) Stands() bool { return k != Nothing }

// MayHoldSkills says whether an agent home that leads to this kind is one to
// place skills in. A home that is not there is left alone.
func (k Kind) MayHoldSkills() bool { return k == Folder }

// HoldsSkill says whether a name in the store that leads to this kind is a
// skill. The CLI keeps its trash there under a hidden name.
func (k Kind) HoldsSkill(name string) bool { return k == Folder && folderName(name) }

// Found is what stands at a skill's name in a home.
type Found struct {
	Kind Kind
	// ShowsStore says that it is the store's own folder, seen through a link.
	ShowsStore bool
	// Fingerprint is the mark of a folder.
	Fingerprint string
}

// Rules are what one run may do in one home.
type Rules struct {
	// Links says that this run puts links and that this home takes them.
	Links bool
	// Force replaces what a person put there.
	Force bool
}

// InOneStep says whether the new one gets to a name without a swap: a link
// where nothing stands. A run that stops leaves all of it or nothing.
func (r Rules) InOneStep(there Kind) bool { return r.Links && !there.Stands() }

// Action is what to do with a skill's name in a home.
type Action int

const (
	LeaveIt Action = iota
	KeepPersons
	MarkAsOurs
	Replace
)

// Verb is the word a placement is reported with.
type Verb string

const (
	Linked    Verb = "linked"
	Copied    Verb = "copied"
	Refreshed Verb = "refreshed"
	Replaced  Verb = "replaced"
)

// Decision is what to do, and the word for it.
type Decision struct {
	Action Action
	Verb   Verb
}

// Decide says what one skill's name in a home becomes. store is the mark of
// the skill in the store. The entry is one that is Settled: Decide does not
// look at Next.
func (e Entry) Decide(found Found, store string, rules Rules) Decision {
	if found.ShowsStore {
		return Decision{Action: LeaveIt}
	}
	switch found.Kind {
	case Nothing:
		if rules.Links {
			return Decision{Replace, Linked}
		}
		return Decision{Replace, Copied}
	case Folder, File:
		marked := found.Kind == Folder && found.Fingerprint != ""
		same := marked && found.Fingerprint == store
		ours := marked && found.Fingerprint == e.Fingerprint
		if !same && !ours && !rules.Force {
			return Decision{Action: KeepPersons}
		}
		if same && !rules.Links {
			return Decision{Action: MarkAsOurs}
		}
	case Link:
	}
	if rules.Links {
		return Decision{Replace, Replaced}
	}
	return Decision{Replace, Refreshed}
}

// Ours is the entry of a copy that is there and equals the store.
func Ours(store string) Entry { return Entry{Mode: modeCopy, Fingerprint: store} }

// LinkTarget is what a home's link to a skill in the store says: a path from
// the home's skills folder, so that the link holds when the user's home
// moves.
func LinkTarget(skill string) string { return path.Join("../..", Store, skill) }

// FingerprintOrder sorts the files of a skill, given as slash paths, in the
// order their mark is taken: folder by folder, and without case where the
// system has none. The marks already recorded on the machines were taken in
// this order.
func FingerprintOrder(files []string, foldCase bool) []string {
	key := func(name string) []string {
		if foldCase {
			name = strings.ToLower(name)
		}
		return strings.Split(name, "/")
	}
	ordered := slices.Clone(files)
	slices.SortStableFunc(ordered, func(a, b string) int { return slices.CompareFunc(key(a), key(b), cmp.Compare) })
	return slices.DeleteFunc(ordered, func(name string) bool { return path.Base(name) == ".DS_Store" })
}
