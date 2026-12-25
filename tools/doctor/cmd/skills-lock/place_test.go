package main

import (
	"cmp"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// user is a throwaway home on the real disk.
type user struct {
	t      *testing.T
	home   string
	tokens int
}

func newUser(t *testing.T) *user {
	t.Helper()
	u := &user{t: t, home: t.TempDir()}
	u.must(os.MkdirAll(filepath.Join(u.home, ".claude"), 0o755))
	return u
}

func (u *user) must(err error) {
	u.t.Helper()
	if err != nil {
		u.t.Fatal(err)
	}
}

func (u *user) path(name string) string { return filepath.Join(u.home, filepath.FromSlash(name)) }

func (u *user) put(name, text string) {
	u.t.Helper()
	u.must(os.MkdirAll(filepath.Dir(u.path(name)), 0o755))
	u.must(os.WriteFile(u.path(name), []byte(text), 0o644))
}

func (u *user) get(name string) string {
	text, err := os.ReadFile(u.path(name))
	if err != nil {
		return ""
	}
	return string(text)
}

// store writes a skill of two files, so that a copy can be half done.
func (u *user) store(version string) { u.skill(".agents/skills/review", version) }

func (u *user) skill(folder, version string) {
	u.t.Helper()
	u.put(folder+"/SKILL.md", version)
	u.put(folder+"/sub/more.md", version)
}

// shows is the version a whole skill has in a folder, or what is wrong.
func (u *user) shows(folder string) string {
	one, more := u.get(folder+"/SKILL.md"), u.get(folder+"/sub/more.md")
	if one != more || one == "" {
		return fmt.Sprintf("broken: %q and %q", one, more)
	}
	return one
}

func (u *user) placer(disk port.Folders) placer {
	return placer{disk: disk, user: u.home, homes: []string{".claude", ".codex"}, token: func() string {
		u.tokens++
		return fmt.Sprintf("%016x", u.tokens)
	}}
}

func (u *user) place(disk port.Folders, rules skills.Rules, names ...string) *skills.Report {
	var records []skills.Record
	for _, name := range names {
		records = append(records, skills.Record{InstalledDir: name})
	}
	return u.placer(disk).place(records, rules)
}

// text is a report as a person reads it.
func text(report *skills.Report) string {
	var lines []string
	for _, message := range report.Messages() {
		lines = append(lines, message.Text)
	}
	return strings.Join(lines, "\n")
}

func (u *user) wantReport(report *skills.Report, exit int, parts ...string) {
	u.t.Helper()
	got := text(report)
	if report.ExitCode() != exit {
		u.t.Errorf("exit %d, want %d:\n%s", report.ExitCode(), exit, got)
	}
	for _, part := range parts {
		if !strings.Contains(got, part) {
			u.t.Errorf("the report has no %q:\n%s", part, got)
		}
	}
}

// leftovers lists the names of unfinished swaps in the Claude home.
func (u *user) leftovers() []string {
	entries, _ := os.ReadDir(u.path(".claude/skills"))
	var names []string
	for _, entry := range entries {
		if strings.Contains(entry.Name(), ".skills-lock-0") || strings.Contains(entry.Name(), ".new") || strings.Contains(entry.Name(), ".skills-lock-probe-") {
			names = append(names, entry.Name())
		}
	}
	return names
}

func needsLinks(t *testing.T) {
	t.Helper()
	if err := os.Symlink(".", filepath.Join(t.TempDir(), "probe")); err != nil {
		t.Skipf("this host makes no symbolic links: %v", err)
	}
}

var copies = skills.Rules{}

func TestPlaceLinksEveryHomeThatExists(t *testing.T) {
	needsLinks(t)
	u := newUser(t)
	u.store("v1")
	links := skills.Rules{Links: true}
	u.wantReport(u.place(system.Folders{}, links, "review"), 0, "   linked    .claude/review", "linked 1, copied 0")
	target, err := os.Readlink(u.path(".claude/skills/review"))
	u.must(err)
	if filepath.ToSlash(target) != "../../.agents/skills/review" {
		t.Errorf("the link says %q", target)
	}
	u.wantReport(u.place(system.Folders{}, links, "review"), 0, "linked 0, copied 0, refreshed 0, replaced 0")
	if _, err := os.Stat(u.path(".codex")); err == nil {
		t.Error("it made a home that was not there")
	}
	if u.get(".claude/skills/"+skills.RecordFile) != "" {
		t.Error("a link needs no record")
	}
}

func TestPlaceTurnsAnUneditedCopyIntoALink(t *testing.T) {
	needsLinks(t)
	u := newUser(t)
	u.store("v1")
	u.skill(".claude/skills/review", "v1")
	u.wantReport(u.place(system.Folders{}, skills.Rules{Links: true}, "review"), 0, "replaced  .claude/review")
	if kind, _ := (system.Folders{}).KindOf(u.path(".claude/skills/review")); kind != skills.Link {
		t.Errorf("it is still a %v", kind)
	}
}

func TestPlaceNeverTouchesTheStoreThroughALinkedSkillsFolder(t *testing.T) {
	needsLinks(t)
	u := newUser(t)
	u.store("v1")
	u.must(os.Symlink(filepath.Join("..", ".agents", "skills"), u.path(".claude/skills")))
	u.wantReport(u.place(system.Folders{}, skills.Rules{Links: true, Force: true}, "review"), 0, "linked 0")
	entries, _ := os.ReadDir(u.path(".agents/skills"))
	if len(entries) != 1 || u.shows(".agents/skills/review") != "v1" {
		t.Errorf("the store changed: %v", entries)
	}
}

func TestPlaceRefreshesItsOwnCopyAndKeepsAnEditedOne(t *testing.T) {
	u := newUser(t)
	u.store("v1")
	u.wantReport(u.place(system.Folders{}, copies, "review"), 0, "copied    .claude/review")
	u.store("v2")
	u.wantReport(u.place(system.Folders{}, copies, "review"), 0, "refreshed .claude/review")
	if got := u.shows(".claude/skills/review"); got != "v2" {
		t.Errorf("the home shows %s", got)
	}
	u.skill(".claude/skills/review", "mine")
	u.store("v3")
	u.wantReport(u.place(system.Folders{}, copies, "review"), 1, "kept (differs from the store; --force replaces): .claude/review")
	if got := u.shows(".claude/skills/review"); got != "mine" {
		t.Errorf("the edit is gone: %s", got)
	}
	u.wantReport(u.place(system.Folders{}, skills.Rules{Force: true}, "review"), 0, "refreshed .claude/review")
	if got := u.shows(".claude/skills/review"); got != "v3" {
		t.Errorf("the home shows %s", got)
	}
}

func TestPlaceReportsWhatTheStoreLacks(t *testing.T) {
	u := newUser(t)
	u.store("v1")
	u.wantReport(u.place(system.Folders{}, copies, "ghost", "review"), 1, "not in the store (run restore): ghost", "copied 1", "missing 1")
}

// A link in the store counts by what it leads to.
func TestPlaceTakesAStoreLinkForWhatItLeadsTo(t *testing.T) {
	needsLinks(t)
	u := newUser(t)
	u.skill("elsewhere/review", "v1")
	u.put("elsewhere/file", "x")
	u.must(os.MkdirAll(u.path(".agents/skills"), 0o755))
	u.must(os.Symlink(u.path("elsewhere/review"), u.path(".agents/skills/review")))
	u.must(os.Symlink(u.path("gone"), u.path(".agents/skills/ghost")))
	u.must(os.Symlink(u.path("elsewhere/file"), u.path(".agents/skills/file")))
	for _, rules := range []skills.Rules{{Links: true}, copies} {
		u.wantReport(u.place(system.Folders{}, rules, "ghost", "file", "review"), 1,
			"not in the store (run restore): ghost", "not in the store (run restore): file", "missing 2", "failed 0")
		if got := u.shows(".claude/skills/review"); got != "v1" {
			t.Errorf("the home shows %s", got)
		}
	}
	for _, name := range []string{"ghost", "file"} {
		if _, err := os.Lstat(u.path(".claude/skills/" + name)); err == nil {
			t.Errorf("it placed %s", name)
		}
	}
}

func TestPlacePassesByAHomeThatLeadsNowhere(t *testing.T) {
	needsLinks(t)
	u := newUser(t)
	u.store("v1")
	u.must(os.Symlink(u.path("gone"), u.path(".codex")))
	u.wantReport(u.place(system.Folders{}, copies, "review"), 0, "copied    .claude/review", "copied 1", "failed 0")
}

// An agent home, or its skills folder, can be a link to a folder elsewhere.
// What stands there then has another way to the store.
func TestPlaceLinksAHomeThatStandsElsewhere(t *testing.T) {
	needsLinks(t)
	links := skills.Rules{Links: true}
	for _, linked := range []string{".codex", ".codex/skills"} {
		u := newUser(t)
		u.store("v1")
		u.must(os.MkdirAll(u.path("data/far/codex"), 0o755))
		u.must(os.MkdirAll(filepath.Dir(u.path(linked)), 0o755))
		u.must(os.Symlink(u.path("data/far/codex"), u.path(linked)))
		u.wantReport(u.place(system.Folders{}, links, "review"), 0, "linked 2, copied 0")
		u.wantReport(u.place(system.Folders{}, links, "review"), 0, "linked 0, copied 0, refreshed 0, replaced 0")
		// An earlier run left links here that lead nowhere.
		u.must(os.Remove(u.path(".codex/skills/review")))
		u.must(os.Symlink("../../.agents/skills/review", u.path(".codex/skills/review")))
		u.wantReport(u.place(system.Folders{}, links, "review"), 0, "replaced 1")
		for _, home := range []string{".claude", ".codex"} {
			if got := u.shows(home + "/skills/review"); got != "v1" {
				t.Errorf("with %s elsewhere %s shows %s", linked, home, got)
			}
		}
	}
}

func TestPlaceWithoutAStoreSaysOnlyThat(t *testing.T) {
	needsLinks(t)
	u := newUser(t)
	report := u.place(system.Folders{}, skills.Rules{Links: true}, "review")
	u.wantReport(report, 1, "not in the store (run restore): review", "linked 0, copied 0")
	if got := text(report); strings.Contains(got, "symlinks") {
		t.Errorf("it speaks of links:\n%s", got)
	}
}

// unwritable is a disk that takes no file.
type unwritable struct{ port.Folders }

func (unwritable) WriteFile(string, []byte) error { return errors.New("it takes no file") }

func TestALinkOnAFreeNameNeedsNoRecord(t *testing.T) {
	needsLinks(t)
	u := newUser(t)
	u.store("v1")
	u.wantReport(u.place(unwritable{system.Folders{}}, skills.Rules{Links: true}, "review"), 0, "linked    .claude/review")
	if got := u.shows(".claude/skills/review"); got != "v1" {
		t.Errorf("the home shows %s", got)
	}
}

func TestALinkOnAFreeNameForgetsTheCopyThatWasThere(t *testing.T) {
	needsLinks(t)
	u := newUser(t)
	u.store("v1")
	u.place(system.Folders{}, copies, "review")
	u.must(os.RemoveAll(u.path(".claude/skills/review")))
	u.wantReport(u.place(system.Folders{}, skills.Rules{Links: true}, "review"), 0, "linked    .claude/review")
	if record := u.get(".claude/skills/" + skills.RecordFile); record != "" {
		t.Errorf("the record still says %s", record)
	}
}

// A run that is killed cannot clean up. The next one takes away the names
// that only this tool makes, and nothing that looks like them.
func TestPlaceTakesAwayWhatAKilledRunLeft(t *testing.T) {
	u := newUser(t)
	u.store("v1")
	drafts := []string{skills.RecordFile + ".12345.new", skills.RecordFile + ".0.new"}
	strangers := []string{skills.RecordFile + ".mine.new", "notes.12345.new", skills.ProbeName("mine")}
	for _, name := range slices.Concat(drafts, strangers) {
		u.put(".claude/skills/"+name, "x")
	}
	probe := u.path(".claude/skills/" + skills.ProbeName("00000000000000ff"))
	linked := os.Symlink(".", probe) == nil
	u.wantReport(u.place(system.Folders{}, copies, "review"), 0, "copied 1", "failed 0")
	for _, name := range drafts {
		if u.get(".claude/skills/"+name) != "" {
			t.Errorf("%s is still there", name)
		}
	}
	if _, err := os.Lstat(probe); linked && err == nil {
		t.Error("the probe is still there")
	}
	for _, name := range strangers {
		if u.get(".claude/skills/"+name) != "x" {
			t.Errorf("it touched %s", name)
		}
	}
}

func TestPlaceSaysWhatItCouldNotTakeAway(t *testing.T) {
	u := newUser(t)
	u.store("v1")
	draft := skills.RecordFile + ".12345.new"
	u.put(".claude/skills/"+draft, "x")
	u.wantReport(u.place(keeping{system.Folders{}}, copies, "review"), 1, "copied 1", "not placed: .claude/"+draft+" (in use)")
}

// keeping refuses to remove a draft.
type keeping struct{ port.Folders }

func (k keeping) Remove(path string) error {
	if strings.HasSuffix(path, ".new") {
		return errors.New("in use")
	}
	return k.Folders.Remove(path)
}

func TestPlaceWritesNothingWhereItCannotTellWhatIsItsOwn(t *testing.T) {
	broken := map[string]string{
		"not JSON":               "{",
		"not a table":            "null",
		"another skill's names":  `{"review":{"mode":"copy","tmp":".other.skills-lock-0123456789abcdef.tmp"}}`,
		"a path":                 `{"review":{"mode":"copy","backup":"../../precious"}}`,
		"a skill that is a path": `{"../x":{"mode":"copy","fingerprint":"1"}}`,
	}
	for name, record := range broken {
		t.Run(name, func(t *testing.T) {
			u := newUser(t)
			u.store("v1")
			u.put("precious/x", "x")
			u.put(".claude/skills/"+skills.RecordFile, record)
			u.wantReport(u.place(system.Folders{}, skills.Rules{Force: true}, "review"), 1, "home not touched: .claude: cannot read skills/"+skills.RecordFile)
			if u.get(".claude/skills/"+skills.RecordFile) != record || u.get(".claude/skills/review/SKILL.md") != "" || u.get("precious/x") != "x" {
				t.Error("it wrote into the home")
			}
		})
	}
}

func TestPlaceLeavesAHomeThatAnotherRunHolds(t *testing.T) {
	u := newUser(t)
	u.store("v1")
	u.must(os.MkdirAll(u.path(".claude/skills"), 0o755))
	u.must(os.MkdirAll(u.path(".codex"), 0o755))
	release, err := system.Folders{}.Lock(u.path(".claude/skills/" + skills.LockFile))
	u.must(err)
	u.wantReport(u.place(system.Folders{}, copies, "review"), 1, "home not touched: .claude: another run holds the lock", "copied    .codex/review")
	release()
	u.wantReport(u.place(system.Folders{}, copies, "review"), 0, "copied    .claude/review")
}

// The names Python used mean nothing here: a person may have made them.
func TestPlaceReportsAndLeavesNamesItDoesNotKnow(t *testing.T) {
	u := newUser(t)
	u.store("v1")
	strangers := []string{".review.skills-lock-old", ".review.skills-lock-tmp", ".review.skills-lock-00000000000000ff.old"}
	for _, name := range strangers {
		u.skill(".claude/skills/"+name, "a person's")
	}
	report := u.place(system.Folders{}, copies, "review")
	for _, name := range strangers {
		u.wantReport(report, 0, "leftover of an unknown swap (not touched; look at it, then remove it yourself): .claude/skills/"+name)
		if got := u.shows(".claude/skills/" + name); got != "a person's" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

var errStopped = errors.New("the run stopped")

// interrupted is a disk whose process ends in its write number `left`: that
// write is done by half where a write can be, and nothing happens after it.
type interrupted struct {
	port.Folders
	left int
}

func (i *interrupted) write(half, whole func() error) error {
	i.left--
	if i.left == 0 {
		return errors.Join(errStopped, half())
	}
	if i.left < 0 {
		return errStopped
	}
	return whole()
}

func none() error { return nil }

func (i *interrupted) WriteFile(path string, text []byte) error {
	draft := func() error { return os.WriteFile(path+".12345.new", text[:len(text)/2], 0o600) }
	return i.write(draft, func() error { return i.Folders.WriteFile(path, text) })
}

func (i *interrupted) Rename(from, to string) error {
	return i.write(none, func() error { return i.Folders.Rename(from, to) })
}

func (i *interrupted) Link(target, path string) error {
	return i.write(none, func() error { return i.Folders.Link(target, path) })
}

func (i *interrupted) Copy(from, to string) error {
	half := func() error {
		return errors.Join(i.MakeFolder(to), i.Folders.Copy(filepath.Join(from, "SKILL.md"), filepath.Join(to, "SKILL.md")))
	}
	return i.write(half, func() error { return i.Folders.Copy(from, to) })
}

func (i *interrupted) Remove(path string) error {
	half := func() error { return i.Folders.Remove(filepath.Join(path, "SKILL.md")) }
	if kind, _ := i.KindOf(path); kind != skills.Folder {
		half = none
	}
	return i.write(half, func() error { return i.Folders.Remove(path) })
}

// Every place run is stopped at each of its writes in turn, the store moves
// on, and the next run goes through (glossary/: placeInterruption).
func TestAPlaceStoppedAnywhereIsPutRightByTheNextRun(t *testing.T) {
	type want struct {
		// after are the versions the home may show after the next run.
		after []string
		kept  bool
	}
	cases := map[string]struct {
		start    func(u *user)
		first    skills.Rules
		declared bool
		want     want
		// writes are what the whole run takes at least; next is the next run.
		writes int
		next   skills.Rules
	}{
		"nothing there": {
			start: func(*user) {}, declared: true, want: want{after: []string{"v3"}},
		},
		"its own copy": {
			start:    func(u *user) { u.store("v1"); u.place(system.Folders{}, copies, "review") },
			declared: true, want: want{after: []string{"v3"}},
		},
		"its own copy of a skill that left the declaration": {
			start: func(u *user) { u.store("v1"); u.place(system.Folders{}, copies, "review") },
			want:  want{after: []string{"v1", "v2"}},
		},
		"a person's edit, replaced by force": {
			start: func(u *user) {
				u.store("v1")
				u.place(system.Folders{}, copies, "review")
				u.skill(".claude/skills/review", "mine")
			},
			first: skills.Rules{Force: true}, declared: true, want: want{after: []string{"mine", "v3"}, kept: true},
		},
		"a person's own folder, replaced by force": {
			start: func(u *user) { u.skill(".claude/skills/review", "mine") },
			first: skills.Rules{Force: true}, declared: true, want: want{after: []string{"mine", "v3"}, kept: true},
		},
		"a link where nothing is": {
			start: func(*user) {}, declared: true, want: want{after: []string{"v3"}}, writes: 3,
			first: skills.Rules{Links: true}, next: skills.Rules{Links: true},
		},
		"a link instead of its own copy": {
			start:    func(u *user) { u.store("v1"); u.place(system.Folders{}, copies, "review") },
			declared: true, want: want{after: []string{"v3"}},
			first: skills.Rules{Links: true}, next: skills.Rules{Links: true},
		},
		"a link instead of a person's edit, by force": {
			start: func(u *user) { u.skill(".claude/skills/review", "mine") },
			first: skills.Rules{Links: true, Force: true}, next: skills.Rules{Links: true},
			declared: true, want: want{after: []string{"mine", "v3"}, kept: true},
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			if c.first.Links {
				needsLinks(t)
			}
			for stop := 1; ; stop++ {
				u := newUser(t)
				c.start(u)
				u.skill(".claude/skills/.review.skills-lock-old", "a person's")
				u.store("v2")
				disk := &interrupted{Folders: system.Folders{}, left: stop}
				u.place(disk, c.first, "review")
				ended := disk.left > 0

				u.store("v3")
				var names []string
				if c.declared {
					names = []string{"review"}
				}
				report := u.place(system.Folders{}, c.next, names...)

				at := fmt.Sprintf("stopped at write %d", stop)
				shown := u.shows(".claude/skills/review")
				if !slices.Contains(c.want.after, shown) {
					t.Errorf("%s: the home shows %s\n%s", at, shown, text(report))
				}
				if kept := strings.Contains(text(report), "⚠️  kept"); kept != (shown == "mine") {
					t.Errorf("%s: it takes %s for the wrong hand:\n%s", at, shown, text(report))
				}
				if left := u.leftovers(); len(left) > 0 {
					t.Errorf("%s: left behind: %v", at, left)
				}
				if got := u.shows(".claude/skills/.review.skills-lock-old"); got != "a person's" {
					t.Errorf("%s: a person's file: %s", at, got)
				}
				if ended {
					if stop <= cmp.Or(c.writes, 5) {
						t.Fatalf("the run ended after only %d writes: the disk is not what stops it", stop-1)
					}
					return
				}
			}
		})
	}
}

// A rename that Windows refuses, because a file in the folder is open, puts
// the old skill back at once.
func TestARefusedRenameLeavesTheOldSkill(t *testing.T) {
	u := newUser(t)
	u.store("v1")
	u.place(system.Folders{}, copies, "review")
	u.store("v2")
	u.wantReport(u.place(&refusing{Folders: system.Folders{}}, copies, "review"), 1, "not placed: .claude/review (in use)")
	if got := u.shows(".claude/skills/review"); got != "v1" {
		t.Errorf("the home shows %s", got)
	}
	if left := u.leftovers(); len(left) > 0 {
		t.Errorf("left behind: %v", left)
	}
	u.wantReport(u.place(system.Folders{}, copies, "review"), 0, "refreshed .claude/review")
}

// refusing refuses to put the new folder at the skill's own name.
type refusing struct{ port.Folders }

func (r *refusing) Rename(from, to string) error {
	if strings.HasSuffix(from, ".tmp") {
		return errors.New("in use")
	}
	return r.Folders.Rename(from, to)
}
