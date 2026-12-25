package main

import (
	"errors"
	"path/filepath"

	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// placer puts the skills of the store into the agent homes of one user.
type placer struct {
	disk port.Folders
	// user is the user's home; homes are the agent homes below it.
	user  string
	homes []string
	// token makes the two names of one swap new every time.
	token func() string
}

func (p placer) store(skill string) string {
	return filepath.Join(p.user, filepath.FromSlash(skills.Store), skill)
}

// place gives every agent home that exists each of the skills. rules.Links
// asks for links; a home that takes none gets copies.
func (p placer) place(records []skills.Record, rules skills.Rules) *skills.Report {
	report := &skills.Report{}
	var held []string
	for _, record := range records {
		if kind, err := p.disk.LeadsTo(p.store(record.InstalledDir)); err != nil || !kind.HoldsSkill(record.InstalledDir) {
			report.Missing(record.InstalledDir)
			continue
		}
		held = append(held, record.InstalledDir)
	}
	for _, folder := range p.homes {
		home := filepath.Join(p.user, folder)
		if kind, err := p.disk.LeadsTo(home); err == nil && !kind.MayHoldSkills() {
			continue
		}
		if p.disk.SameFolder(filepath.Join(home, "skills"), p.store("")) {
			continue // the store itself, seen through a link
		}
		if err := p.placeIn(folder, held, rules, report); err != nil {
			report.Untouched(folder, err.Error())
		}
	}
	return report
}

// placeIn does one home under its lock. What an earlier run left there is
// put right first. An error means that the home was left as it was.
func (p placer) placeIn(folder string, held []string, rules skills.Rules, report *skills.Report) error {
	dir := filepath.Join(p.user, folder, "skills")
	if err := p.disk.MakeFolder(dir); err != nil {
		return err
	}
	release, err := p.disk.Lock(filepath.Join(dir, skills.LockFile))
	if err != nil {
		return err
	}
	defer release()

	raw, err := p.disk.ReadFile(filepath.Join(dir, skills.RecordFile))
	if err != nil {
		return err
	}
	record, err := skills.ParsePlacementRecord(raw)
	if err != nil {
		return errors.New("cannot read skills/" + skills.RecordFile + ": " + err.Error())
	}
	present, err := p.disk.List(dir)
	if err != nil {
		return err
	}
	report.Unlisted(folder, record.Unlisted(present))

	h := &home{placer: p, folder: folder, dir: dir, record: record, report: report}
	h.dropScraps(present)
	stuck := h.repairAll()
	h.rules = skills.Rules{Links: rules.Links && h.takesLinks(), Force: rules.Force}
	if rules.Links && !h.rules.Links {
		report.NoLinks()
	}
	for _, skill := range held {
		if stuck[skill] {
			continue // reported by repairAll; its leftovers still need their names
		}
		if err := h.place(skill); err != nil {
			report.Failed(folder+"/"+skill, err)
		}
	}
	return nil
}

// home is one agent home while its lock is held.
type home struct {
	placer
	folder string
	dir    string
	record skills.PlacementRecord
	rules  skills.Rules
	report *skills.Report
	// way is how a link here leads to the store.
	way string
}

func (h *home) at(name string) string { return filepath.Join(h.dir, name) }

// write changes one entry of the record on the disk, then here.
func (h *home) write(skill string, entry skills.Entry) error {
	if h.record.Says(skill, entry) {
		return nil
	}
	changed := h.record.With(skill, entry)
	text, err := changed.Render()
	if err != nil {
		return err
	}
	if text == nil {
		err = h.disk.Remove(h.at(skills.RecordFile))
	} else {
		err = h.disk.WriteFile(h.at(skills.RecordFile), text)
	}
	if err != nil {
		return err
	}
	h.record = changed
	return nil
}

// dropScraps removes what a killed run left and no record names.
func (h *home) dropScraps(present []string) {
	for _, name := range present {
		if kind, err := h.disk.KindOf(h.at(name)); err != nil || !skills.Scrap(name, kind) {
			continue
		}
		if err := h.disk.Remove(h.at(name)); err != nil {
			h.report.Failed(h.folder+"/"+name, err)
		}
	}
}

// repairAll finishes or undoes every swap that an earlier run left half
// done, and says which ones it could not.
func (h *home) repairAll() (stuck map[string]bool) {
	stuck = map[string]bool{}
	for _, skill := range h.record.Interrupted() {
		restored, err := h.repair(skill)
		if err != nil {
			h.report.Failed(h.folder+"/"+skill, err)
			stuck[skill] = true
		} else if restored {
			h.report.Recovered(h.folder + "/" + skill)
		}
	}
	return stuck
}

// repair puts right what an interrupted swap left, by the names its entry
// holds and by nothing else.
func (h *home) repair(skill string) (restored bool, err error) {
	entry := h.record[skill]
	seen, err := h.leftovers(skill, entry)
	if err != nil {
		return false, err
	}
	todo := entry.RepairOf(seen)
	if todo.DropTmp {
		err = h.disk.Remove(h.at(entry.Tmp))
	}
	if err == nil && todo.Restore {
		err = h.disk.Rename(h.at(entry.Backup), h.at(skill))
	}
	if err == nil && todo.DropBackup {
		err = h.disk.Remove(h.at(entry.Backup))
	}
	if err != nil {
		return false, err
	}
	found, err := h.find(skill)
	if err != nil {
		return false, err
	}
	return todo.Restore, h.write(skill, entry.Settled(found.Fingerprint))
}

func (h *home) leftovers(skill string, entry skills.Entry) (skills.Leftovers, error) {
	name, errName := h.disk.KindOf(h.at(skill))
	tmp, errTmp := h.disk.KindOf(h.at(entry.Tmp))
	backup, errBackup := h.disk.KindOf(h.at(entry.Backup))
	return skills.Leftovers{Name: name, Tmp: tmp, Backup: backup}, errors.Join(errName, errTmp, errBackup)
}

// find reads what stands at a skill's name.
func (h *home) find(skill string) (skills.Found, error) {
	kind, err := h.disk.KindOf(h.at(skill))
	found := skills.Found{Kind: kind, ShowsStore: h.disk.SameFolder(h.store(skill), h.at(skill))}
	if err != nil || kind != skills.Folder || found.ShowsStore {
		return found, err
	}
	found.Fingerprint, err = h.disk.Fingerprint(h.at(skill))
	return found, err
}

// takesLinks tries once per home whether this process may make links there,
// and finds the way to the store: a home that is itself a link stands in
// another folder, and from there only the full path leads to the store. Where
// neither leads to it, there is no store and so no skill to link.
func (h *home) takesLinks() bool {
	store := h.store("")
	for _, way := range []string{skills.WayToStore, store} {
		h.way = way
		probe := h.at(skills.ProbeName(h.token()))
		if err := h.disk.Link(way, probe); err != nil {
			return false
		}
		leads := h.disk.SameFolder(probe, store)
		if err := h.disk.Remove(probe); err != nil {
			return false
		}
		if leads {
			return true
		}
	}
	return true
}

// link makes a link to a skill of the store.
func (h *home) link(skill, name string) error {
	return h.disk.Link(filepath.Join(h.way, skill), h.at(name))
}

// place makes one skill's name in this home what the core decides.
func (h *home) place(skill string) error {
	found, err := h.find(skill)
	if err != nil {
		return err
	}
	store := ""
	if found.Kind == skills.Folder {
		if store, err = h.disk.Fingerprint(h.store(skill)); err != nil {
			return err
		}
	}
	decision := h.record[skill].Decide(found, store, h.rules)
	switch decision.Action {
	case skills.LeaveIt:
		return h.write(skill, skills.Entry{})
	case skills.KeepPersons:
		h.report.Kept(h.folder + "/" + skill)
		return nil
	case skills.MarkAsOurs:
		return h.write(skill, skills.Ours(store))
	case skills.Replace:
	}
	if err := h.put(skill, found.Kind); err != nil {
		// Put the old one back now; if that fails too, the next run does it.
		_, again := h.repair(skill)
		return errors.Join(err, again)
	}
	h.report.Placed(decision.Verb, h.folder+"/"+skill)
	return nil
}

// put gives a skill's name what the store holds. A link where nothing stands
// needs no record while it is made: it shows by itself whose it is.
func (h *home) put(skill string, there skills.Kind) error {
	if !h.rules.InOneStep(there) {
		return h.swap(skill, there.Stands())
	}
	if err := h.link(skill, skill); err != nil {
		return err
	}
	return h.write(skill, skills.Entry{})
}

// swap makes the new one under a temporary name, moves the old one aside,
// and renames the new one into place. The record always names what is on the
// disk before it is there, so that the next run can finish or undo a swap
// that stopped anywhere (glossary/: swap, recovery).
func (h *home) swap(skill string, occupied bool) error {
	tmp, backup := skills.SwapNames(skill, h.token())
	entry := h.record[skill].Named(tmp, backup)
	if err := h.write(skill, entry); err != nil {
		return err
	}
	if h.rules.Links {
		if err := h.link(skill, tmp); err != nil {
			return err
		}
	} else {
		if err := h.disk.Copy(h.store(skill), h.at(tmp)); err != nil {
			return err
		}
		next, err := h.disk.Fingerprint(h.at(tmp))
		if err != nil {
			return err
		}
		entry = entry.Ready(next)
		if err := h.write(skill, entry); err != nil {
			return err
		}
	}
	if occupied {
		if err := h.disk.Rename(h.at(skill), h.at(backup)); err != nil {
			return err
		}
	}
	if err := h.disk.Rename(h.at(tmp), h.at(skill)); err != nil {
		return err
	}
	if occupied {
		if err := h.disk.Remove(h.at(backup)); err != nil {
			return err
		}
	}
	return h.write(skill, entry.Swapped())
}
