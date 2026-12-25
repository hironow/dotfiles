package homeswitch_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/homeswitch"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/homeswitch/fake"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

const (
	registration = "/h/.claude/settings.json"
	scripts      = `{"model":"opus","hooks":{"Pre":[{"hooks":[{"command":"script"}]}]}}`
	guards       = `{"model":"opus","hooks":{"Pre":[{"hooks":[{"command":"guard"}]}]}}`
)

var (
	place = switchjournal.Place{OS: "linux", Binary: "agent-hook", Data: "/d", State: "/s"}
	older = release("0000000000000000", "a")
	newer = release("1111111111111111", "b")
)

func release(id, digit string) switchjournal.Release {
	return switchjournal.Release{Path: "/d/releases/" + id + "/agent-hook", ID: id, SHA256: strings.Repeat(digit, 64)}
}

func machine(disk *fake.Disk) (homeswitch.Switcher, *fake.Releases) {
	releases := &fake.Releases{
		Disk: disk, At: place, Broken: map[string]bool{},
		All: map[string]switchjournal.Release{older.Path: older, newer.Path: newer},
	}
	return homeswitch.Switcher{Place: place, Disk: disk, Releases: releases}, releases
}

// scene is one switch of the home "claude".
type scene struct {
	name     string
	kind     switchjournal.Kind
	link     string // what the link was, "" when there was none
	old, new string // the registration, "" when there was none
	was, is  bool   // the mark
}

var scenes = []scene{
	{"register", switchjournal.Register, older.Path, scripts, guards, false, false},
	{"register a new home", switchjournal.Register, "", "", `{"hooks":{"Pre":[]}}`, false, false},
	{"install", switchjournal.Install, older.Path, scripts, guards, true, false},
	{"unregister", switchjournal.Unregister, newer.Path, guards, scripts, false, true},
}

func (sc scene) disk() *fake.Disk {
	disk := fake.NewDisk()
	if sc.link != "" {
		disk.Links[place.Link("claude")] = sc.link
	}
	if sc.old != "" {
		disk.Files[registration] = []byte(sc.old)
	}
	if sc.was {
		disk.Files[place.Mark("claude")] = []byte{}
	}
	return disk
}

func (sc scene) begin() switchjournal.Switch {
	journal := switchjournal.Journal{
		Home: "claude", Kind: sc.kind,
		File: switchjournal.FileChange{Path: registration, New: []byte(sc.new)},
		Mark: switchjournal.MarkChange{Path: place.Mark("claude"), Old: sc.was, New: sc.is},
	}
	if sc.old != "" {
		journal.File.Old = []byte(sc.old)
	}
	if sc.kind != switchjournal.Unregister {
		journal.Release = &newer
		journal.Link = &switchjournal.LinkChange{Path: place.Link("claude"), Old: sc.link, New: newer.Path}
	}
	return switchjournal.Begin(journal, place)
}

// ended says how a disk is neither the old home nor the new one, or "".
func (sc scene) ended(disk *fake.Disk, how switchjournal.Status) string {
	_, marked := disk.Files[place.Mark("claude")]
	file, link := string(disk.Files[registration]), disk.Links[place.Link("claude")]
	target := newer.Path
	if sc.kind == switchjournal.Unregister {
		target = sc.link
	}
	isNew := file == sc.new && marked == sc.is && link == target
	// A file that the switch made stays without hooks, and a link that it
	// made stays: neither runs anything.
	isOld := (file == sc.old || sc.old == "" && file == "{}\n") && marked == sc.was && (link == sc.link || sc.link == "")
	_, journal := disk.Files[place.Journal("claude")]
	switch {
	case journal:
		return "the journal is still there"
	case how == switchjournal.Committed && !isNew, how == switchjournal.Restored && !isOld, !isNew && !isOld:
		return fmt.Sprintf("file %q, marked %v, link %q", file, marked, link)
	}
	return ""
}

func TestASwitchReachesTheDisk(t *testing.T) {
	for _, sc := range scenes {
		disk := sc.disk()
		switcher, _ := machine(disk)
		how := switcher.Run(sc.begin())
		if how != (switchjournal.Result{Status: switchjournal.Committed}) {
			t.Errorf("%s: %+v", sc.name, how)
		}
		if problem := sc.ended(disk, switchjournal.Committed); problem != "" {
			t.Errorf("%s: %s", sc.name, problem)
		}
	}
}

// steps counts the operations of a switch in which nothing goes wrong.
func (sc scene) steps() int {
	disk := sc.disk()
	switcher, _ := machine(disk)
	switcher.Run(sc.begin())
	return disk.Done
}

// One operation that fails, whether or not it took effect, gives back the
// old home in the same run.
func TestAFailureAnywhereGivesBackTheOldHome(t *testing.T) {
	for _, sc := range scenes {
		for at := 1; at <= sc.steps(); at++ {
			for _, worked := range []bool{false, true} {
				disk := sc.disk()
				disk.Faults = []fake.Fault{{At: at, Worked: worked}}
				switcher, _ := machine(disk)
				how := switcher.Run(sc.begin())
				if how.Status != switchjournal.Restored || !strings.Contains(how.Reason, fake.ErrFault.Error()) {
					t.Errorf("%s, operation %d, worked %v: %+v", sc.name, at, worked, how)
				}
				if problem := sc.ended(disk, how.Status); problem != "" {
					t.Errorf("%s, operation %d, worked %v: %s", sc.name, at, worked, problem)
				}
			}
		}
	}
}

// recovered is the home after the next run. Nothing may be left to a person:
// only the machine went off.
func (sc scene) recovered(t *testing.T, disk *fake.Disk, about string) {
	t.Helper()
	disk.Restart()
	switcher, _ := machine(disk)
	all, err := switcher.Recover()
	if err != nil || len(all) > 1 {
		t.Fatalf("%s: %+v, %v", about, all, err)
	}
	how := switchjournal.Status("")
	if len(all) == 1 {
		how = all[0].Status
		if all[0].Home != "claude" || how == switchjournal.Stopped {
			t.Errorf("%s: %+v", about, all[0])
		}
	}
	if problem := sc.ended(disk, how); problem != "" {
		t.Errorf("%s, recovered as %q: %s", about, how, problem)
	}
}

// The machine goes off at any operation, also while it takes a switch back
// and while it recovers. The run after that ends in the old home or the new.
func TestAMachineThatGoesOffIsRecovered(t *testing.T) {
	for _, sc := range scenes {
		steps := sc.steps()
		for at := 1; at <= steps; at++ {
			for _, worked := range []bool{false, true} {
				off := fake.Fault{At: at, Worked: worked, Off: true}
				about := fmt.Sprintf("%s, off at %d, worked %v", sc.name, at, worked)

				cut := sc.disk()
				cut.Faults = []fake.Fault{off}
				switcher, _ := machine(cut)
				if how := switcher.Run(sc.begin()); how.Status != switchjournal.Stopped {
					t.Errorf("%s: %+v", about, how)
				}
				sc.recovered(t, cut.Copy(), about)

				for again := 1; again <= steps+10; again += 3 {
					// off again, while the next run recovers
					disk := cut.Copy()
					disk.Restart(fake.Fault{At: again, Worked: worked, Off: true})
					switcher, _ := machine(disk)
					_, _ = switcher.Recover()
					sc.recovered(t, disk, fmt.Sprintf("%s, and at %d of the recovery", about, again))

					// off while a failed switch is taken back
					disk = sc.disk()
					disk.Faults = []fake.Fault{{At: at, Worked: worked}, {At: at + again, Off: true}}
					switcher, _ = machine(disk)
					switcher.Run(sc.begin())
					sc.recovered(t, disk, fmt.Sprintf("%s, failed instead, and off %d later", about, again))
				}
			}
		}
	}
}

func TestAReleaseThatDoesNotRunIsTakenBack(t *testing.T) {
	sc := scenes[0]
	disk := sc.disk()
	switcher, releases := machine(disk)
	releases.Broken[newer.Path] = true
	how := switcher.Run(sc.begin())
	if how != (switchjournal.Result{Status: switchjournal.Restored, Reason: "selftest: exit status 1"}) || sc.ended(disk, how.Status) != "" {
		t.Errorf("%+v, %s", how, sc.ended(disk, how.Status))
	}

	// Its bytes changed since the switch was planned.
	disk = sc.disk()
	switcher, releases = machine(disk)
	releases.All[newer.Path] = release(newer.ID, "c")
	if how := switcher.Run(sc.begin()); how.Status != switchjournal.Restored || !strings.Contains(how.Reason, "SHA-256") {
		t.Errorf("%+v", how)
	}
}

func TestAHomeAsItIsSeen(t *testing.T) {
	disk := fake.NewDisk()
	switcher, _ := machine(disk)
	seen, err := switcher.Look("codex", "/h/.codex/hooks.json")
	if err != nil || seen.Link != "" || seen.File != nil || seen.Mark != "" || seen.Journal {
		t.Errorf("nothing there: %+v, %v", seen, err)
	}
	disk.Links[place.Link("codex")] = older.Path
	disk.Files["/h/.codex/hooks.json"] = []byte("{}")
	disk.Others[place.Mark("codex")] = true
	disk.Files[place.Journal("codex")] = []byte("x")
	seen, err = switcher.Look("codex", "/h/.codex/hooks.json")
	if err != nil || seen.Link != switchjournal.Symlink || seen.Target != older.Path || string(seen.File) != "{}" || seen.Mark != switchjournal.Other || !seen.Journal {
		t.Errorf("%+v, %v", seen, err)
	}
	for at := 1; at <= 4; at++ {
		disk.Restart(fake.Fault{At: at})
		if _, err := switcher.Look("codex", "/h/.codex/hooks.json"); err == nil {
			t.Errorf("operation %d failed, and the look did not", at)
		}
	}
}

// The first journal that a person has to look at stops the recovery, with
// the homes after it as they are.
func TestARecoveryStopsAtWhatItCannotRead(t *testing.T) {
	disk := scenes[0].disk()
	disk.Faults = []fake.Fault{{At: scenes[0].steps(), Off: true}} // before the journal goes
	switcher, _ := machine(disk)
	switcher.Run(scenes[0].begin())
	disk.Restart()
	disk.Files[place.Journal("codex")] = []byte("{}")
	disk.Files[place.Journal("work-a")] = []byte("{}")
	disk.Files["/s/switch.lock"] = []byte("{}")

	all, err := switcher.Recover()
	if err != nil || len(all) != 2 || all[0].Home != "claude" || all[0].Status != switchjournal.Committed || all[1].Home != "codex" || all[1].Status != switchjournal.Stopped {
		t.Fatalf("%+v, %v", all, err)
	}
	if !strings.HasPrefix(all[1].Reason, place.Journal("codex")+": ") || disk.Files[place.Journal("codex")] == nil || disk.Files[place.Journal("work-a")] == nil {
		t.Errorf("%+v, files %v", all[1], disk.Files)
	}
}

func TestARecoveryThatCannotLookSaysSo(t *testing.T) {
	for at := 1; at <= 2; at++ { // the names, the journal
		disk := fake.NewDisk()
		disk.Files[place.Journal("codex")] = []byte("{}")
		disk.Faults = []fake.Fault{{At: at}}
		switcher, _ := machine(disk)
		if all, err := switcher.Recover(); err == nil || len(all) != 0 {
			t.Errorf("operation %d: %+v, %v", at, all, err)
		}
	}
}
