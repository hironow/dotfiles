package switchjournal

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
)

const (
	oldRelease = "/d/releases/0000000000000000/agent-hook"
	newRelease = "/d/releases/1111111111111111/agent-hook"
	scripts    = `{"hooks":{"Pre":[{"hooks":[{"command":"script"}]}]},"model":"opus"}`
	guards     = `{"hooks":{"Pre":[{"hooks":[{"command":"guard"}]}]},"model":"opus"}`
	persons    = `{"hooks":{"Pre":[{"hooks":[{"command":"mine"}]}]},"model":"opus"}`
)

// machine is a home on a disk that only this test has.
type machine struct {
	link    string // the target, "" when there is none
	file    []byte
	marked  bool
	journal []byte
	release bool // what the link names is the journal's release, and it runs
}

func (m machine) seen() Seen {
	seen := Seen{File: m.file, Target: m.link, Journal: m.journal != nil}
	if m.link != "" {
		seen.Link = Symlink
	}
	if m.marked {
		seen.Mark = RegularFile
	}
	return seen
}

func (m *machine) carryOut(step Step) error {
	switch step.Do {
	case Write:
		m.journal = step.Journal.Bytes()
	case SwitchLink, PutLinkBack:
		m.link = step.Target
	case WriteFile:
		m.file = step.File
	case SetMark:
		m.marked = step.Marked
	case CheckRelease, SelfTest:
		if !m.release || m.link != step.Journal.Release.Path {
			return fmt.Errorf("%s: not the release", step.Do)
		}
	case Remove:
		m.journal = nil
	case Finish:
	}
	return nil
}

// scene is one kind of switch from one home.
type scene struct {
	name    string
	journal Journal
	before  machine
}

func scenes() []scene {
	journal := func(kind Kind, oldLink string, oldFile, newFile []byte, oldMark, newMark bool) Journal {
		j := Journal{
			Home: "claude", Kind: kind,
			File: FileChange{"/h/.claude/settings.json", oldFile, newFile},
			Mark: MarkChange{"/s/uninstalled/claude", oldMark, newMark},
		}
		if kind != Unregister {
			j.Release = &Release{newRelease, "1111111111111111", strings.Repeat("a", 64)}
			j.Link = &LinkChange{"/d/current/claude/agent-hook", oldLink, newRelease}
		}
		return j
	}
	var all []scene
	add := func(name string, j Journal) {
		link := oldRelease
		if j.Link != nil {
			link = j.Link.Old
		}
		all = append(all, scene{name, j, machine{link: link, file: j.File.Old, marked: j.Mark.Old, release: true}})
	}
	add("register", journal(Register, oldRelease, []byte(scripts), []byte(guards), false, false))
	add("register, no link", journal(Register, "", []byte(scripts), []byte(guards), false, false))
	add("register, no file", journal(Register, "", nil, []byte(guards), false, false))
	add("register, no hooks", journal(Register, "", []byte(`{"model":"opus"}`), []byte(guards), false, false))
	add("register, empty hooks", journal(Register, "", []byte(`{"hooks":{},"model":"opus"}`), []byte(guards), false, false))
	add("register, the same link", journal(Register, newRelease, []byte(scripts), []byte(guards), false, false))
	add("install", journal(Install, oldRelease, []byte(scripts), []byte(guards), true, false))
	add("install, no link", journal(Install, "", []byte(scripts), []byte(guards), true, false))
	add("install, the same file", journal(Install, oldRelease, []byte(guards), []byte(guards), true, false))
	add("unregister", journal(Unregister, "", []byte(guards), []byte(scripts), false, true))
	add("unregister, marked", journal(Unregister, "", []byte(guards), []byte(scripts), true, true))
	add("unregister, no hooks left", journal(Unregister, "", []byte(guards), []byte(`{"model":"opus"}`), false, true))
	return all
}

// upset is what goes wrong in a run, and before which of its steps.
type upset struct {
	cut  int // the machine stops before this step
	torn int // this step does its work, and the machine stops before it says so
	fail int // this step does nothing, and says so
	late int // this step does its work, and says that it failed
	edit int // someone writes the registration before this step
}

var calm = upset{-1, -1, -1, -1, -1}

// run carries out a switch. It ends early when the machine stops.
func run(t *testing.T, m *machine, s Switch, u upset) (result Result, over bool, steps []Do) {
	t.Helper()
	for n := range 60 {
		if n == u.edit {
			m.file = []byte(persons)
		}
		var step Step
		step, s = s.Next(m.seen())
		if step.Do == Finish {
			result, over = s.Over()
			if !over {
				t.Fatal("it finished, and is not over")
			}
			return result, true, steps
		}
		if n == u.cut {
			return Result{}, false, steps
		}
		steps = append(steps, step.Do)
		err := error(nil)
		if n != u.fail {
			err = m.carryOut(step)
		}
		if n == u.torn {
			return Result{}, false, steps
		}
		if n == u.fail || n == u.late {
			err = fmt.Errorf("step %d failed", n)
		}
		if err != nil {
			s = s.Failed(err.Error())
		}
	}
	t.Fatalf("no end: %v", steps)
	return Result{}, false, nil
}

// recover is what the next run does first.
func (m *machine) recover(t *testing.T) (Result, bool) {
	t.Helper()
	if m.journal == nil {
		return Result{}, false
	}
	journal, err := Parse(m.journal, "claude", posix)
	if err != nil {
		t.Fatalf("the journal does not read: %v", err)
	}
	result, _, _ := run(t, m, Resume(journal), calm)
	return result, true
}

func hooksAre(raw, want []byte) bool { return hooksOf(raw).SameHooks(hooksOf(want)) }

func (sc scene) isOld(m machine) bool {
	// A link that was not there may stay: nothing names it.
	link := sc.journal.Link == nil || m.link == sc.journal.Link.Old || sc.journal.Link.Old == ""
	return link && hooksAre(m.file, sc.journal.File.Old) && m.marked == sc.journal.Mark.Old
}

func (sc scene) isNew(m machine) bool {
	link := sc.journal.Link == nil || m.link == sc.journal.Link.New
	return link && hooksAre(m.file, sc.journal.File.New) && m.marked == sc.journal.Mark.New
}

func TestASwitchCommits(t *testing.T) {
	for _, sc := range scenes() {
		t.Run(sc.name, func(t *testing.T) {
			m := sc.before
			result, _, steps := run(t, &m, Begin(sc.journal, posix), calm)
			if result != (Result{Committed, ""}) || !sc.isNew(m) || m.journal != nil {
				t.Fatalf("%+v: link %s, marked %v, file %s, journal %s", result, m.link, m.marked, m.file, m.journal)
			}
			if !same(m.file, sc.journal.File.New) {
				t.Errorf("file %s, want %s", m.file, sc.journal.File.New)
			}
			// A guard is only registered when the link names its release.
			link, file := slices.Index(steps, SwitchLink), slices.Index(steps, WriteFile)
			if link >= 0 && file >= 0 && link > file {
				t.Errorf("the registration came before the link: %v", steps)
			}
		})
	}
}

func TestTheStepsOfASwitch(t *testing.T) {
	want := map[string][]Do{
		"register":                {Write, SwitchLink, Write, WriteFile, Write, CheckRelease, SelfTest, CheckRelease, Remove},
		"register, the same link": {Write, Write, WriteFile, Write, CheckRelease, SelfTest, CheckRelease, Remove},
		"install":                 {Write, SwitchLink, Write, WriteFile, Write, SetMark, Write, CheckRelease, SelfTest, CheckRelease, Remove},
		"install, the same file":  {Write, SwitchLink, Write, Write, SetMark, Write, CheckRelease, SelfTest, CheckRelease, Remove},
		"unregister":              {Write, WriteFile, Write, SetMark, Write, Remove},
		"unregister, marked":      {Write, WriteFile, Write, Write, Remove},
	}
	for _, sc := range scenes() {
		if steps, ok := want[sc.name]; ok {
			m := sc.before
			if _, _, got := run(t, &m, Begin(sc.journal, posix), calm); !slices.Equal(got, steps) {
				t.Errorf("%s: %v, want %v", sc.name, got, steps)
			}
		}
	}
}

// Wherever a switch is cut, and whether or not the step it was cut at had
// worked, the next run ends in the old home or the new one.
func TestACutSwitchEndsOldOrNew(t *testing.T) {
	for _, sc := range scenes() {
		m := sc.before
		_, _, steps := run(t, &m, Begin(sc.journal, posix), calm)
		for n := range steps {
			for name, u := range map[string]upset{"before": {n, -1, -1, -1, -1}, "after": {-1, n, -1, -1, -1}} {
				t.Run(fmt.Sprintf("%s/%s step %d", sc.name, name, n), func(t *testing.T) {
					m := sc.before
					if _, over, _ := run(t, &m, Begin(sc.journal, posix), u); over {
						t.Fatal("it was not cut")
					}
					result, pending := m.recover(t)
					switch {
					case m.journal != nil:
						t.Fatalf("the journal is still there: %+v", result)
					case !pending && n > 0 && name == "before":
						t.Fatal("no journal, and the switch had begun")
					case result.Status == Restored && result.Reason != "recovering interrupted change":
						t.Errorf("restored: %s", result.Reason)
					case result.Status == Committed && !sc.isNew(m), result.Status == Restored && !sc.isOld(m), !sc.isOld(m) && !sc.isNew(m):
						t.Errorf("%+v: link %s, marked %v, file %s", result, m.link, m.marked, m.file)
					}
				})
			}
		}
	}
}

// The way back can be cut as well, at any step, again and again.
func TestACutWayBackEndsOld(t *testing.T) {
	for _, sc := range scenes() {
		for first := range 12 {
			for second := range 10 {
				for _, torn := range []bool{false, true} {
					m := sc.before
					if _, over, _ := run(t, &m, Begin(sc.journal, posix), upset{first, -1, -1, -1, -1}); over || m.journal == nil {
						continue
					}
					journal, err := Parse(m.journal, "claude", posix)
					if err != nil {
						t.Fatal(err)
					}
					u := upset{second, -1, -1, -1, -1}
					if torn {
						u = upset{-1, second, -1, -1, -1}
					}
					run(t, &m, Resume(journal), u)
					result, _ := m.recover(t)
					if m.journal != nil || !sc.isOld(m) && !sc.isNew(m) {
						t.Errorf("%s, cut at %d and %d: %+v: link %s, marked %v, file %s", sc.name, first, second, result, m.link, m.marked, m.file)
					}
				}
			}
		}
	}
}

// A step that fails turns the switch around in the same run.
func TestAFailedStepIsTakenBack(t *testing.T) {
	for _, sc := range scenes() {
		m := sc.before
		_, _, steps := run(t, &m, Begin(sc.journal, posix), calm)
		for n := range steps {
			for name, u := range map[string]upset{"undone": {-1, -1, n, -1, -1}, "done": {-1, -1, -1, n, -1}} {
				t.Run(fmt.Sprintf("%s/step %d, %s", sc.name, n, name), func(t *testing.T) {
					m := sc.before
					result, _, _ := run(t, &m, Begin(sc.journal, posix), u)
					if result != (Result{Restored, fmt.Sprintf("step %d failed", n)}) || !sc.isOld(m) || m.journal != nil {
						t.Errorf("%+v: link %s, marked %v, file %s, journal %s", result, m.link, m.marked, m.file, m.journal)
					}
					if result.Status == Restored && sc.journal.File.Old != nil && !same(m.file, sc.journal.File.Old) {
						t.Errorf("the file is not the old one, byte by byte: %s", m.file)
					}
				})
			}
		}
	}
}

// When the way back does not work either, the journal stays for the next run.
func TestAWayBackThatFailsKeepsTheJournal(t *testing.T) {
	for _, sc := range scenes() {
		for stage, order := range restore(sc.journal.Kind) {
			m := sc.before
			s := Begin(sc.journal, posix)
			for m.journal == nil || !bytes.Contains(m.journal, []byte(`"verify"`)) {
				var step Step
				step, s = s.Next(m.seen())
				if err := m.carryOut(step); err != nil {
					t.Fatal(err)
				}
			}
			s = s.Failed("the selftest failed")
			for range stage + 1 {
				_, s = s.Next(m.seen())
			}
			result, over := s.Failed("the disk is full").Over()
			if !over || result != (Result{Stopped, "the disk is full"}) {
				t.Errorf("%s, %s: %+v, over %v", sc.name, order, result, over)
			}
			if _, pending := m.recover(t); !pending || m.journal != nil || !sc.isOld(m) && !sc.isNew(m) {
				t.Errorf("%s, %s: the next run did not finish it", sc.name, order)
			}
		}
	}
}

// Someone may write the registration at any moment. What they wrote stays.
func TestAnEditIsNeverLost(t *testing.T) {
	for _, sc := range scenes() {
		m := sc.before
		_, _, steps := run(t, &m, Begin(sc.journal, posix), calm)
		written := slices.Index(steps, WriteFile)
		for n := range len(steps) + 1 {
			for cut := n - 1; cut <= len(steps)+6; cut++ {
				m := sc.before
				result, over, _ := run(t, &m, Begin(sc.journal, posix), upset{max(cut, n), -1, -1, -1, n})
				if cut < n {
					// not cut at all
					m = sc.before
					result, over, _ = run(t, &m, Begin(sc.journal, posix), upset{-1, -1, -1, -1, n})
				}
				if !over {
					result, _ = m.recover(t)
				}
				if !hooksAre(m.file, []byte(persons)) {
					t.Fatalf("%s, edited before step %d, cut at %d: the edit is lost: %+v, %s", sc.name, n, cut, result, m.file)
				}
				if result.Status == Stopped && (m.journal == nil || !strings.HasPrefix(result.Reason, "file.hooks: ")) {
					t.Fatalf("%s, edited before step %d, cut at %d: %+v, journal %s", sc.name, n, cut, result, m.journal)
				}
				if over && n <= written && n > 0 && result.Status != Abandoned {
					t.Errorf("%s, edited before step %d of %v: %+v", sc.name, n, steps, result)
				}
				if result.Status == Abandoned && (m.journal != nil || sc.journal.Link != nil && sc.journal.Link.Old != "" && m.link != sc.journal.Link.Old) {
					t.Errorf("%s: abandoned with the link at %s", sc.name, m.link)
				}
			}
		}
	}
}

// Another member of the same file is not the switch's: it stays as it is,
// and does not stop the way back.
func TestTheWayBackChangesOnlyTheHooks(t *testing.T) {
	for _, sc := range scenes() {
		m := sc.before
		s := Begin(sc.journal, posix)
		for m.journal == nil || !bytes.Contains(m.journal, []byte(`"verify"`)) {
			var step Step
			step, s = s.Next(m.seen())
			if err := m.carryOut(step); err != nil {
				t.Fatal(err)
			}
		}
		file, err := registrationfile.Parse(m.file)
		if err != nil {
			t.Fatal(err)
		}
		other, err := registrationfile.Parse([]byte(`{"theme":"dark"}`))
		if err != nil {
			t.Fatal(err)
		}
		m.file = other.WithHooksOf(file).Bytes()
		if result, _, _ := run(t, &m, s.Failed("no"), calm); result.Status != Restored {
			t.Fatalf("%s: %+v", sc.name, result)
		}
		if want := other.WithHooksOf(hooksOf(sc.journal.File.Old)); !hooksOf(m.file).Equal(want) {
			t.Errorf("%s: %s, want %s", sc.name, m.file, want.Bytes())
		}
	}
}

// What is there and is neither the old nor the new stops the switch, and the
// journal says what it was about.
func TestWhatIsNotTheSwitchsStopsIt(t *testing.T) {
	all := scenes()
	at := func(name string) scene {
		return all[slices.IndexFunc(all, func(sc scene) bool { return sc.name == name })]
	}
	for _, c := range []struct {
		name, scene string
		stage       Stage
		seen        func(*Seen)
		want        string
	}{
		{"another link", "register", Link, func(s *Seen) { s.Target = "/elsewhere" }, `link: /d/current/claude/agent-hook points at "/elsewhere"; expected "` + oldRelease + `" or "` + newRelease + `"`},
		{"the link is gone", "register", File, func(s *Seen) { s.Link, s.Target = Nothing, "" }, `link: /d/current/claude/agent-hook points at ""; expected "` + oldRelease + `" or "` + newRelease + `"`},
		{"a file for the link", "register, no link", Link, func(s *Seen) { s.Link, s.Target = RegularFile, "" }, "link: /d/current/claude/agent-hook is not a symlink"},
		{"a mark of someone else", "register", Verify, func(s *Seen) { s.Mark = RegularFile }, "mark: /s/uninstalled/claude is there: true; expected false"},
		{"a mark that went", "unregister, marked", File, func(s *Seen) { s.Mark = Nothing }, "mark: /s/uninstalled/claude is there: false; expected true"},
		{"a directory for the mark", "install", Mark, func(s *Seen) { s.Mark = Other }, "mark: /s/uninstalled/claude is not a file"},
		{"a file that does not read", "register", RestoreFile, func(s *Seen) { s.File = []byte("{") }, "file.hooks: /h/.claude/settings.json: invalid JSON"},
		{"other hooks", "install", RestoreMark, func(s *Seen) { s.File = []byte(persons) }, "file.hooks: the hooks in /h/.claude/settings.json are neither the old nor the new ones"},
	} {
		sc := at(c.scene)
		sc.journal.Stage = c.stage
		m := sc.before
		seen := m.seen()
		seen.Journal = true
		c.seen(&seen)
		s := Resume(sc.journal)
		if s.end == Restored {
			// Whether the way back is under way or not, the same is wrong.
			s.left = restore(sc.journal.Kind)
		}
		step, s := s.Next(seen)
		if result, over := s.Over(); step.Do != Finish || !over || result.Status != Stopped || !strings.HasPrefix(result.Reason, c.want) {
			t.Errorf("%s: %s, %+v, want %s", c.name, step.Do, result, c.want)
		}
	}
}

// Each stage of the way back relies on the ones before it.
func TestWhatIsRestoredHasToStay(t *testing.T) {
	sc := scenes()[6] // install: all three parts change
	for _, c := range []struct {
		name  string
		steps int // of the way back that are done: a write and an act each
		undo  func(*machine)
		want  string
	}{
		{"the mark", 2, func(m *machine) { m.marked = false }, "mark: /s/uninstalled/claude is not as it was any more"},
		{"the mark, at the end", 6, func(m *machine) { m.marked = false }, "mark: /s/uninstalled/claude is not as it was any more"},
		{"the file", 4, func(m *machine) { m.file = []byte(guards) }, "file.hooks: the hooks in /h/.claude/settings.json are not the old ones any more"},
		{"the file, at the end", 6, func(m *machine) { m.file = []byte(guards) }, "file.hooks: the hooks in /h/.claude/settings.json are not the old ones any more"},
		{"the link, at the end", 6, func(m *machine) { m.link = newRelease }, "link: /d/current/claude/agent-hook is not as it was any more"},
	} {
		m := sc.before
		m.link, m.file, m.marked = newRelease, []byte(guards), false
		journal := sc.journal
		journal.Stage = RestoreMark
		m.journal = journal.Bytes()
		s := Resume(journal)
		for range c.steps {
			var step Step
			step, s = s.Next(m.seen())
			if err := m.carryOut(step); err != nil {
				t.Fatal(err)
			}
		}
		c.undo(&m)
		result, _, _ := run(t, &m, s, calm)
		if result != (Result{Stopped, c.want}) || m.journal == nil {
			t.Errorf("%s: %+v, want %s", c.name, result, c.want)
		}
	}
}

func TestVerifyTurnsAroundWhatDidNotTake(t *testing.T) {
	sc := scenes()[6]
	for name, c := range map[string]struct {
		change func(*machine)
		want   string
	}{
		"the old hooks are back": {func(m *machine) { m.file = []byte(scripts) }, "the registration is not the new one"},
		"the mark is back":       {func(m *machine) { m.marked = true }, "the uninstall mark is not as it should be"},
		"another release":        {func(m *machine) { m.release = false }, "check the release: not the release"},
	} {
		// At each of the three checks.
		for n := range 3 {
			m := sc.before
			m.link, m.file, m.marked = newRelease, []byte(guards), false
			journal := sc.journal
			journal.Stage = Verify
			m.journal = journal.Bytes()
			s := Resume(journal)
			for range n {
				var step Step
				step, s = s.Next(m.seen())
				if err := m.carryOut(step); err != nil {
					t.Fatal(err)
				}
			}
			c.change(&m)
			want := c.want
			if name == "another release" && n == 1 {
				want = "run the selftest: not the release"
			}
			if result, _, _ := run(t, &m, s, calm); result != (Result{Restored, want}) || !sc.isOld(m) || m.journal != nil {
				t.Errorf("%s, check %d: %+v, want %s", name, n, result, want)
			}
		}
	}
}

func TestASwitchDoesNotBeginOverAnother(t *testing.T) {
	sc := scenes()[0]
	m := sc.before
	m.journal = []byte("another")
	result, _, steps := run(t, &m, Begin(sc.journal, posix), calm)
	if result != (Result{Stopped, "pending journal; recover first"}) || len(steps) != 0 || string(m.journal) != "another" {
		t.Errorf("%+v after %v", result, steps)
	}
}

// A home that cannot be looked at gives no Seen to go on from.
func TestTwoFailuresInARowEndIt(t *testing.T) {
	s := Begin(scenes()[0].journal, posix).Failed("no access")
	if result, over := s.Over(); over {
		t.Fatalf("over after one: %+v", result)
	}
	if result, over := s.Failed("still no access").Over(); !over || result != (Result{Stopped, "still no access"}) {
		t.Errorf("%+v, over %v", result, over)
	}
}

// Nothing is on the disk while the first look at the home fails.
func TestAHomeThatIsNotSeenAtFirst(t *testing.T) {
	sc := scenes()[0]
	m := sc.before
	if result, _, steps := run(t, &m, Begin(sc.journal, posix).Failed("no access"), calm); result != (Result{Restored, "no access"}) || len(steps) != 0 {
		t.Errorf("%+v after %v", result, steps)
	}
	// Another switch's journal is never written over.
	m.journal = []byte("another")
	if result, _, steps := run(t, &m, Begin(sc.journal, posix).Failed("no access"), calm); result.Status != Stopped || len(steps) != 0 {
		t.Errorf("%+v after %v", result, steps)
	}
}

// What the next run could not read is not begun.
func TestASwitchThatCouldNotBeRecoveredIsRefused(t *testing.T) {
	for name, c := range map[string]struct {
		change func(*Journal)
		want   string
	}{
		"a home sync does not know": {func(j *Journal) { j.Home = "elsewhere" }, "unknown journal home"},
		"a relative file":           {func(j *Journal) { j.File.Path = "settings.json" }, "file.path: expected an absolute path"},
		"no kind":                   {func(j *Journal) { j.Kind = "" }, "unknown journal kind"},
		"no new file":               {func(j *Journal) { j.File.New = nil }, "file.new: invalid JSON"},
	} {
		journal := scenes()[0].journal
		c.change(&journal)
		result, over := Begin(journal, posix).Over()
		if !over || result.Status != Stopped || !strings.HasPrefix(result.Reason, c.want) {
			t.Errorf("%s: %+v, over %v, want %s", name, result, over, c.want)
		}
	}
}

func TestOnePartAloneNeedsNoJournal(t *testing.T) {
	was := Journal{
		Home: "claude",
		Link: &LinkChange{"/d/current/claude/agent-hook", oldRelease, newRelease},
		File: FileChange{Path: "/h/.claude/settings.json", Old: []byte(scripts)},
		Mark: MarkChange{Path: "/s/uninstalled/claude", Old: true},
	}
	before := machine{link: oldRelease, file: []byte(scripts), marked: true, release: true}
	for _, c := range []struct {
		step Step
		want machine
	}{
		{Step{Do: SwitchLink, Target: newRelease}, machine{link: newRelease, file: []byte(scripts), marked: true}},
		{Step{Do: WriteFile, File: []byte(guards)}, machine{link: oldRelease, file: []byte(guards), marked: true}},
		{Step{Do: SetMark}, machine{link: oldRelease, file: []byte(scripts)}},
		{Step{Do: Finish}, before},
	} {
		m := before
		s := Alone(was, c.step)
		if key, file := s.Home(); key != "claude" || file != was.File.Path {
			t.Errorf("%s: the home %s, %s", c.step.Do, key, file)
		}
		result, _, _ := run(t, &m, s, calm)
		if result != (Result{Committed, ""}) || m.link != c.want.link || !same(m.file, c.want.file) || m.marked != c.want.marked || m.journal != nil {
			t.Errorf("%s: %+v, %+v", c.step.Do, result, m)
		}

		// It is its own first and last step, so a failure ends it.
		_, s = s.Next(before.seen())
		if result, over := s.Failed("no").Over(); !over || result != (Result{Stopped, "no"}) {
			t.Errorf("%s, failed: %+v, over %v", c.step.Do, result, over)
		}
		if result, over := Alone(was, c.step).Failed("not seen").Over(); !over || result != (Result{Stopped, "not seen"}) {
			t.Errorf("%s, not seen: %+v, over %v", c.step.Do, result, over)
		}
	}
	for part, change := range map[string]func(*machine){
		"/h/.claude/settings.json":     func(m *machine) { m.file = []byte(persons) },
		"/s/uninstalled/claude":        func(m *machine) { m.marked = false },
		"/d/current/claude/agent-hook": func(m *machine) { m.link = "/elsewhere" },
	} {
		m := before
		change(&m)
		changed := m
		result, _, _ := run(t, &m, Alone(was, Step{Do: WriteFile, File: []byte(guards)}), calm)
		if result != (Result{Stopped, part + " changed while sync ran; run sync again"}) || !same(m.file, changed.file) {
			t.Errorf("%s: %+v, file %s", part, result, m.file)
		}
	}
	// A switch that leaves the link alone does not ask about it.
	was.Link = nil
	m := before
	m.link = "/elsewhere"
	if result, _, _ := run(t, &m, Alone(was, Step{Do: SetMark}), calm); result.Status != Committed {
		t.Errorf("%+v", result)
	}
}

func TestARecoveryReadsTheJournalItFinds(t *testing.T) {
	sc := scenes()[0]
	journal := sc.journal
	journal.Stage = File
	m := sc.before
	m.link, m.journal = newRelease, journal.Bytes()
	if result, _, _ := run(t, &m, posix.Recovery("claude", m.journal), calm); result != (Result{Restored, "recovering interrupted change"}) || !sc.isOld(m) {
		t.Errorf("%+v, %+v", result, m)
	}
	for _, raw := range []string{"", "{}", string(journal.Bytes())} {
		result, over := posix.Recovery("codex", []byte(raw)).Over()
		if !over || result.Status != Stopped || !strings.HasPrefix(result.Reason, posix.Journal("codex")+": ") {
			t.Errorf("%q: %+v, over %v", raw, result, over)
		}
	}
}

func TestWhatNoSyncMakesIsUnreadable(t *testing.T) {
	for _, c := range []struct {
		seen Seen
		want string
	}{
		{Seen{}, ""},
		{Seen{Link: Symlink, Target: "/x", Mark: RegularFile}, ""},
		{Seen{Link: RegularFile}, posix.Link("codex") + " is not a symlink"},
		{Seen{Link: Other}, posix.Link("codex") + " is not a symlink"},
		{Seen{Mark: Other}, posix.Mark("codex") + " is not a file"},
		{Seen{Mark: Symlink}, posix.Mark("codex") + " is not a file"},
	} {
		if got := c.seen.Unreadable("codex", posix); got != c.want {
			t.Errorf("%+v: %q, want %q", c.seen, got, c.want)
		}
	}
}

func TestAReleaseIsCheckedByItsPathAndItsBytes(t *testing.T) {
	want := Release{newRelease, "1111111111111111", "aa"}
	if err := want.Check(want); err != nil {
		t.Error(err)
	}
	for _, linked := range []Release{{oldRelease, "0000000000000000", "aa"}, {newRelease, "1111111111111111", "bb"}, {}} {
		if want.Check(linked) == nil {
			t.Errorf("%+v passed", linked)
		}
	}
}
