package switchjournal

import (
	"bytes"
	"fmt"
	"slices"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
)

// Entry is what is at a path, without following a symlink.
type Entry string

const (
	Nothing     Entry = ""
	Symlink     Entry = "symlink"
	RegularFile Entry = "file"
	Other       Entry = "other"
)

// Seen is a home as it is now.
type Seen struct {
	Link    Entry
	Target  string // the link's target as it is written, when Link is a symlink
	File    []byte // the registration file, nil when there is none
	Mark    Entry
	Journal bool // the home's journal is on the disk
}

// Unreadable says what in a home is of a kind that no sync makes, or "".
func (s Seen) Unreadable(home string, at Place) string {
	switch {
	case s.Link != Nothing && s.Link != Symlink:
		return at.Link(home) + " is not a symlink"
	case s.Mark != Nothing && s.Mark != RegularFile:
		return at.Mark(home) + " is not a file"
	}
	return ""
}

// Do is what one step does.
type Do string

const (
	// Write puts the journal on the disk, before the stage it names.
	Write Do = "write the journal"
	// SwitchLink points the link at a release.
	SwitchLink Do = "switch the link"
	// PutLinkBack writes the link's old target, whatever it names.
	PutLinkBack Do = "put the link back"
	WriteFile   Do = "write the registration"
	SetMark     Do = "set the mark"
	// CheckRelease compares the release the link names with the journal's.
	CheckRelease Do = "check the release"
	// SelfTest runs the release through the link.
	SelfTest Do = "run the selftest"
	// Remove takes the journal off the disk: the switch is over.
	Remove Do = "remove the journal"
	// Finish does nothing: Result says how the switch ended.
	Finish Do = "finish"
)

// Step is one change, or one check, that the shell carries out.
type Step struct {
	Do      Do
	Journal Journal // for Write, and what a step's paths come from
	Target  string  // for SwitchLink and PutLinkBack
	File    []byte  // for WriteFile
	Marked  bool    // for SetMark
}

// Status is how a switch ended.
type Status string

const (
	// Committed is the new home.
	Committed Status = "committed"
	// Restored is the old home.
	Restored Status = "restored"
	// Abandoned is the old link, beside a registration someone changed.
	Abandoned Status = "abandoned"
	// Stopped leaves the journal for a person: what is there is neither the
	// old nor the new value, or it cannot be written.
	Stopped Status = "stopped"
)

// Result is how a switch ended, and why it did not commit.
type Result struct {
	Status Status
	Reason string
}

// Switch is a switch under way.
type Switch struct {
	journal Journal
	alone   Step    // the one step of a switch without a journal
	left    []Stage // the stages to go, the current one first
	at      phase
	end     Status // how it ends when no stage is left
	reason  string
	failed  bool // the last step failed, and the way back is not chosen yet
	over    bool
}

// phase is where a switch is within its stage.
type phase int

const (
	beginning phase = iota // no journal of this switch yet
	entering               // the stage's name is to be written
	acting
	checked // the release is checked, and is to run
	tested  // it ran, and may have changed meanwhile
)

// Begin is a new switch. It refuses one whose journal the next run could not
// read, because that run could not finish it either.
func Begin(journal Journal, at Place) Switch {
	left := forward(journal.Kind)
	journal.Stage = Link
	if len(left) > 0 {
		journal.Stage = left[0]
	}
	if _, err := Parse(journal.Bytes(), journal.Home, at); err != nil {
		return Refused(err.Error())
	}
	return Switch{journal: journal, left: left, end: Committed}
}

// Alone is a change of one part, or of none when the step is Finish. It
// needs no journal, because the disk changes one part whole or not at all.
// was says what the home held when the step was chosen.
func Alone(was Journal, step Step) Switch {
	step.Journal = was
	return Switch{journal: was, alone: step, end: Committed}
}

// Refused is a switch that does nothing, and why.
func Refused(reason string) Switch { return Switch{}.stop(reason) }

// Recovery is what is left of the switch whose journal was found. One that
// does not read stops, so that a person looks.
func (p Place) Recovery(home string, journal []byte) Switch {
	read, err := Parse(journal, home, p)
	if err != nil {
		return Refused(p.Journal(home) + ": " + err.Error())
	}
	return Resume(read)
}

// Resume is what is left of a switch that a run before this one began: a
// switch that got to its last stage is checked again, and every other one
// goes back.
func Resume(journal Journal) Switch {
	s := Switch{journal: journal, left: []Stage{journal.Stage}, end: Committed, at: acting}
	if journal.Stage == Verify {
		return s
	}
	return s.back("recovering interrupted change")
}

// Home is the home whose switch it is, and its registration file.
func (s Switch) Home() (key, file string) { return s.journal.Home, s.journal.File.Path }

// Over is how the switch ended, and whether it did.
func (s Switch) Over() (Result, bool) { return Result{s.end, s.reason}, s.over }

// Failed is the switch after its last step did not work, or after the home
// could not be looked at. A way back that does not work ends it.
func (s Switch) Failed(reason string) Switch {
	if s.alone.Do != "" || s.end != Committed || s.failed {
		return s.stop(reason)
	}
	s.failed, s.reason, s.over = true, reason, false
	return s
}

func (s Switch) stop(reason string) Switch {
	s.end, s.reason, s.over = Stopped, reason, true
	return s
}

// back turns the switch around: the stages it got to, from the last one.
func (s Switch) back(reason string) Switch {
	stage, order := s.journal.Stage, restore(s.journal.Kind)
	s.left, s.at, s.end, s.reason, s.failed = nil, entering, Restored, reason, false
	switch {
	case stage == Abandon:
		s.left, s.end = []Stage{Abandon}, Abandoned
	case slices.Contains(order, stage):
		s.left = order[slices.Index(order, stage):]
	default:
		stages := forward(s.journal.Kind)
		reached := stages[:slices.Index(stages, stage)+1]
		for _, step := range order {
			if slices.Contains(reached, undoes(step)) {
				s.left = append(s.left, step)
			}
		}
	}
	return s
}

// undoes is the stage that a stage of the way back takes back.
func undoes(stage Stage) Stage {
	switch stage {
	case RestoreLink:
		return Link
	case RestoreFile:
		return File
	default:
		return Mark
	}
}

// Next is what to do now, from what is there, and the switch as it is once
// that is done. When the step does not work, call Failed on that switch.
func (s Switch) Next(seen Seen) (Step, Switch) {
	if s.alone.Do != "" && !s.over {
		if changed := s.journal.changed(seen); changed != "" {
			return Step{Do: Finish}, s.stop(changed + " changed while sync ran; run sync again")
		}
		s.over = true
		return s.alone, s
	}
	for !s.over {
		var step Step
		if step, s = s.step(seen); step.Do != "" {
			step.Journal = s.journal
			return step, s
		}
	}
	return Step{Do: Finish}, s
}

// step is one step, or none when the switch only got further.
func (s Switch) step(seen Seen) (Step, Switch) {
	switch {
	case s.at == beginning && seen.Journal:
		return Step{}, s.stop("pending journal; recover first")
	case s.failed && !seen.Journal && s.journal.Stage == forward(s.journal.Kind)[0]:
		// The first write did not work, so nothing has changed.
		s.end, s.over = Restored, true
		return Step{}, s
	case s.failed:
		return Step{}, s.back(s.reason)
	}
	if problem := s.foreign(seen); problem != "" {
		return Step{}, s.stop(problem)
	}
	if len(s.left) == 0 {
		s.over = true
		return Step{Do: Remove}, s
	}
	switch s.at {
	case beginning, entering:
		s.journal.Stage, s.at = s.left[0], acting
		return Step{Do: Write}, s
	default:
		return s.act(seen)
	}
}

// done is the switch at its next stage.
func (s Switch) done() Switch {
	s.left, s.at = s.left[1:], entering
	return s
}

func (s Switch) act(seen Seen) (Step, Switch) {
	j := s.journal
	switch s.left[0] {
	case Link:
		if j.Link != nil && seen.Target != j.Link.New {
			return Step{Do: SwitchLink, Target: j.Link.New}, s.done()
		}
	case File:
		switch {
		case !same(seen.File, j.File.Old):
			s.journal.Stage = Abandon
			return Step{}, s.back("settings changed before the file step")
		case !same(j.File.New, j.File.Old):
			return Step{Do: WriteFile, File: j.File.New}, s.done()
		}
	case Mark:
		return s.mark(seen, j.Mark.New)
	case RestoreMark:
		return s.mark(seen, j.Mark.Old)
	case RestoreFile:
		if now, old := hooksOf(seen.File), hooksOf(j.File.Old); !now.SameHooks(old) {
			return Step{Do: WriteFile, File: putBack(now, old, j.File.Old)}, s.done()
		}
	case RestoreLink, Abandon:
		if j.Link != nil && j.Link.Old != "" && seen.Target != j.Link.Old {
			return Step{Do: PutLinkBack, Target: j.Link.Old}, s.done()
		}
	case Verify:
		return s.verify(seen)
	}
	return Step{}, s.done()
}

func (s Switch) mark(seen Seen, wanted bool) (Step, Switch) {
	if (seen.Mark != Nothing) == wanted {
		return Step{}, s.done()
	}
	return Step{Do: SetMark, Marked: wanted}, s.done()
}

// verify checks the release, runs it, and checks again: the run may take as
// long as its time limit, and the home can change meanwhile.
func (s Switch) verify(seen Seen) (Step, Switch) {
	switch j := s.journal; {
	case !hooksOf(seen.File).SameHooks(hooksOf(j.File.New)):
		return Step{}, s.back("the registration is not the new one")
	case (seen.Mark != Nothing) != j.Mark.New:
		return Step{}, s.back("the uninstall mark is not as it should be")
	case j.Release == nil:
		return Step{}, s.done()
	}
	switch s.at {
	case checked:
		s.at = tested
		return Step{Do: SelfTest}, s
	case tested:
		return Step{Do: CheckRelease}, s.done()
	default:
		s.at = checked
		return Step{Do: CheckRelease}, s
	}
}

// foreign says what in the home is not this switch's: neither the old value
// nor the new one, or not restored where it has to be. "" is nothing.
func (s Switch) foreign(seen Seen) string {
	j := s.journal
	if link := j.Link; link != nil {
		switch {
		case seen.Link != Nothing && seen.Link != Symlink:
			return "link: " + link.Path + " is not a symlink"
		case seen.Target != link.Old && seen.Target != link.New:
			return fmt.Sprintf("link: %s points at %q; expected %q or %q", link.Path, seen.Target, link.Old, link.New)
		case s.end != Committed && len(s.left) == 0 && link.Old != "" && seen.Target != link.Old:
			return "link: " + link.Path + " is not as it was any more"
		}
	}
	marked := seen.Mark != Nothing
	switch {
	case marked && seen.Mark != RegularFile:
		return "mark: " + j.Mark.Path + " is not a file"
	case marked != j.Mark.Old && marked != j.Mark.New:
		return fmt.Sprintf("mark: %s is there: %t; expected %t", j.Mark.Path, marked, j.Mark.Old)
	case s.end != Restored:
		return ""
	}
	now, err := registrationfile.Parse(seen.File)
	if err != nil {
		return fmt.Sprintf("file.hooks: %s: %v", j.File.Path, err)
	}
	isOld := now.SameHooks(hooksOf(j.File.Old))
	order := restore(j.Kind)
	before := order[:len(order)-len(s.left)]
	switch {
	case !isOld && !now.SameHooks(hooksOf(j.File.New)):
		return "file.hooks: the hooks in " + j.File.Path + " are neither the old nor the new ones"
	case !isOld && slices.Contains(before, RestoreFile):
		return "file.hooks: the hooks in " + j.File.Path + " are not the old ones any more"
	case marked != j.Mark.Old && slices.Contains(before, RestoreMark):
		return "mark: " + j.Mark.Path + " is not as it was any more"
	}
	return ""
}

// changed names a part that is not as it was, or is "".
func (j Journal) changed(seen Seen) string {
	switch {
	case !same(seen.File, j.File.Old):
		return j.File.Path
	case (seen.Mark != Nothing) != j.Mark.Old:
		return j.Mark.Path
	case j.Link != nil && seen.Target != j.Link.Old:
		return j.Link.Path
	}
	return ""
}

func same(first, second []byte) bool {
	return bytes.Equal(first, second) && (first == nil) == (second == nil)
}

// hooksOf reads a registration that was read before without a problem.
func hooksOf(raw []byte) registrationfile.File {
	file, _ := registrationfile.Parse(raw)
	return file
}

// putBack is the file as it is now with its old hooks. Everything else in it
// is not the switch's, so it stays; a file that nobody else changed becomes
// the old one, byte by byte.
func putBack(now, old registrationfile.File, raw []byte) []byte {
	file := now.WithHooksOf(old)
	if raw != nil && file.Equal(old) {
		return raw
	}
	return file.Bytes()
}
