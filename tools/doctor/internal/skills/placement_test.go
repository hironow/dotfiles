package skills_test

import (
	"maps"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
)

const (
	token  = "0123456789abcdef"
	tmp    = ".review.skills-lock-0123456789abcdef.tmp"
	backup = ".review.skills-lock-0123456789abcdef.old"
)

func TestSwapNamesAreReadBack(t *testing.T) {
	gotTmp, gotBackup := skills.SwapNames("review", token)
	if gotTmp != tmp || gotBackup != backup {
		t.Fatalf("%s and %s", gotTmp, gotBackup)
	}
	if got := skills.ProbeName(token); got != ".skills-lock-probe-"+token {
		t.Errorf("the probe is %s", got)
	}
	record := skills.PlacementRecord{}.With("review", skills.Entry{Mode: "copy", Fingerprint: "old"}.Named(tmp, backup).Ready("new"))
	text, err := record.Render()
	if err != nil {
		t.Fatal(err)
	}
	read, err := skills.ParsePlacementRecord(text)
	if err != nil || !maps.Equal(read, record) {
		t.Errorf("%s was read as %+v (%v)", text, read, err)
	}
}

func TestTheSwapNameOfASkillOfOneLetterIsReadBack(t *testing.T) {
	name, _ := skills.SwapNames("a", token)
	text := []byte(`{"a": {"tmp": "` + name + `"}}`)
	if record, err := skills.ParsePlacementRecord(text); err != nil || record["a"].Tmp != name {
		t.Errorf("%s was read as %+v (%v)", text, record, err)
	}
}

func TestARecordSaysExactlyWhatItHolds(t *testing.T) {
	record := skills.PlacementRecord{"a": skills.Ours("1")}
	for name, test := range map[string]struct {
		skill string
		entry skills.Entry
		want  bool
	}{
		"the same entry":           {"a", skills.Ours("1"), true},
		"another fingerprint":      {"a", skills.Ours("2"), false},
		"a skill it does not have": {"b", skills.Ours("1"), false},
	} {
		if got := record.Says(test.skill, test.entry); got != test.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestParsePlacementRecord(t *testing.T) {
	record, err := skills.ParsePlacementRecord([]byte(`{"review": {"mode": "copy", "fingerprint": "f"}}`))
	if err != nil || record["review"] != (skills.Entry{Mode: "copy", Fingerprint: "f"}) {
		t.Errorf("what Python wrote is %+v (%v)", record, err)
	}
	if record, err := skills.ParsePlacementRecord(nil); err != nil || len(record) != 0 || record == nil {
		t.Errorf("no file is %+v (%v)", record, err)
	}
	for name, broken := range map[string]string{
		"not JSON":               `{`,
		"no table":               `null`,
		"a list":                 `[]`,
		"a hidden skill":         `{".git": {}}`,
		"a path":                 `{"a/b": {}}`,
		"the temporary name":     `{"review": {"tmp": "SKILL"}}`,
		"another skill's":        `{"other": {"tmp": "` + tmp + `"}}`,
		"a backup as temporary":  `{"review": {"tmp": "` + backup + `"}}`,
		"a temporary as backup":  `{"review": {"backup": "` + tmp + `"}}`,
		"a name Python made":     `{"review": {"backup": ".review.skills-lock-old"}}`,
		"a token too long":       `{"review": {"tmp": ".review.skills-lock-` + token + `0.tmp"}}`,
		"no token":               `{"review": {"tmp": ".review.skills-lock-.tmp"}}`,
		"a path behind the name": `{"review": {"backup": ".review.skills-lock-` + token + `/../x.old"}}`,
	} {
		if record, err := skills.ParsePlacementRecord([]byte(broken)); err == nil {
			t.Errorf("%s was read as %+v", name, record)
		}
	}
}

func TestARecordChangesOneEntryAndKeepsTheFormer(t *testing.T) {
	one := skills.PlacementRecord{"a": skills.Ours("1"), "b": skills.Ours("2")}
	changed := one.With("a", skills.Ours("3")).With("b", skills.Entry{})
	if !maps.Equal(changed, skills.PlacementRecord{"a": skills.Ours("3")}) || len(one) != 2 || one["a"] != skills.Ours("1") {
		t.Errorf("%+v from %+v", changed, one)
	}
	if text, err := changed.With("a", skills.Entry{}).Render(); text != nil || err != nil {
		t.Errorf("an empty record has the text %q (%v)", text, err)
	}
	if text, err := changed.Render(); err != nil || string(text) != "{\n  \"a\": {\n    \"mode\": \"copy\",\n    \"fingerprint\": \"3\"\n  }\n}\n" {
		t.Errorf("the text is %q (%v)", text, err)
	}
}

func TestInterruptedListsEverySwapThatDidNotEnd(t *testing.T) {
	record := skills.PlacementRecord{"d": {Next: "n"}, "c": {Tmp: "t"}, "b": {Backup: "b"}, "a": skills.Ours("1")}
	want(t, "interrupted", record.Interrupted(), []string{"b", "c", "d"})
}

func TestUnlistedNamesWhatLooksLikeASwapAndIsNone(t *testing.T) {
	record := skills.PlacementRecord{"review": {Tmp: tmp, Backup: backup}}
	present := []string{
		tmp, backup, "review", ".skills-lock-state.json", ".skills-lock.lock", ".skills-lock-probe-" + token,
		".tdd.skills-lock-" + token + ".tmp", ".review.skills-lock-fedcba9876543210.old", ".review.skills-lock-tmp", ".review.skills-lock-old",
		".review.skills-lock-0123.old", ".review.skills-lock-" + token + ".bak", ".review.skills-lock-0123456789abcdeg.old",
		"review.skills-lock-old", ".skills-lock-old", ".review.skills-lock-old.md", ".review.skills-lock-",
	}
	want(t, "unlisted", record.Unlisted(present), []string{
		".tdd.skills-lock-" + token + ".tmp", ".review.skills-lock-fedcba9876543210.old", ".review.skills-lock-tmp", ".review.skills-lock-old",
	})
}

func TestRepairOf(t *testing.T) {
	const there, link = skills.Folder, skills.Link
	entry := skills.Entry{}.Named(tmp, backup)
	for seen, wanted := range map[skills.Leftovers]skills.Repair{
		{}:                                       {},
		{Name: there}:                            {},
		{Tmp: there}:                             {DropTmp: true},
		{Name: there, Tmp: link}:                 {DropTmp: true},
		{Backup: there}:                          {Restore: true},
		{Name: link, Backup: there}:              {DropBackup: true},
		{Tmp: there, Backup: link}:               {DropTmp: true, Restore: true},
		{Name: there, Tmp: there, Backup: there}: {DropTmp: true, DropBackup: true},
	} {
		if got := entry.RepairOf(seen); got != wanted {
			t.Errorf("%+v: %+v, want %+v", seen, got, wanted)
		}
		// Without a name in the entry the look was at the whole folder.
		if got := (skills.Entry{Next: "new"}).RepairOf(seen); got != (skills.Repair{}) {
			t.Errorf("%+v without names: %+v", seen, got)
		}
	}
}

func TestTheEntryOfASwap(t *testing.T) {
	before := skills.Ours("old")
	named := before.Named(tmp, backup)
	ready := named.Ready("new")
	for name, c := range map[string]struct{ got, want skills.Entry }{
		"before it makes anything":            {named, skills.Entry{Mode: "copy", Fingerprint: "old", Tmp: tmp, Backup: backup}},
		"before the first rename":             {ready, skills.Entry{Mode: "copy", Fingerprint: "old", Next: "new", Tmp: tmp, Backup: backup}},
		"after a copy":                        {ready.Swapped(), skills.Ours("new")},
		"after a link":                        {named.Swapped(), skills.Entry{}},
		"repaired, the new one is there":      {ready.Settled("new"), skills.Ours("new")},
		"repaired, the old one is there":      {ready.Settled("old"), before},
		"repaired, a person's edit is there":  {ready.Settled("mine"), before},
		"repaired before it knew the new one": {named.Settled(""), before},
		"repaired where nothing was before":   {skills.Entry{}.Named(tmp, backup).Settled(""), skills.Entry{}},
	} {
		if c.got != c.want {
			t.Errorf("%s: %+v, want %+v", name, c.got, c.want)
		}
	}
}

// A link counts by what it leads to. One that leads nowhere holds nothing.
func TestOnlyAFolderHoldsSkills(t *testing.T) {
	for kind, wanted := range map[skills.Kind]bool{skills.Nothing: false, skills.File: false, skills.Folder: true, skills.Link: false} {
		if kind.MayHoldSkills() != wanted || kind.HoldsSkill("review") != wanted {
			t.Errorf("kind %d: a home %v, a skill %v", kind, kind.MayHoldSkills(), kind.HoldsSkill("review"))
		}
		if kind.Stands() != (kind != skills.Nothing) {
			t.Errorf("kind %d: stands %v", kind, kind.Stands())
		}
		if kind.HoldsSkill(".trash") {
			t.Errorf("kind %d: the CLI's trash is no skill", kind)
		}
	}
}

// Only a link on a free name gets there in one step.
func TestInOneStep(t *testing.T) {
	links, copies := skills.Rules{Links: true}, skills.Rules{}
	for _, kind := range []skills.Kind{skills.Nothing, skills.Link, skills.Folder, skills.File} {
		if got := links.InOneStep(kind); got != (kind == skills.Nothing) {
			t.Errorf("a link at a name of kind %d: %v", kind, got)
		}
		if copies.InOneStep(kind) {
			t.Errorf("a copy at a name of kind %d is one step", kind)
		}
	}
}

func TestScrapIsOnlyWhatAKilledRunLeaves(t *testing.T) {
	probe, draft := skills.ProbeName(token), skills.RecordFile+".2718281828.new"
	if !skills.Scrap(probe, skills.Link) || !skills.Scrap(draft, skills.File) {
		t.Error("its own probe and its own draft are scrap")
	}
	for name, kinds := range map[string][]skills.Kind{
		probe: {skills.Nothing, skills.Folder, skills.File}, draft: {skills.Nothing, skills.Folder, skills.Link},
	} {
		for _, kind := range kinds {
			if skills.Scrap(name, kind) {
				t.Errorf("%s of kind %d is not what a run leaves", name, kind)
			}
		}
	}
	for _, name := range []string{
		"review", skills.RecordFile, skills.LockFile, tmp, backup, "x" + probe, probe + "0", skills.ProbeName("mine"), skills.ProbeName(""),
		"x" + draft, draft + "x", skills.RecordFile + ".new", skills.RecordFile + "..new", skills.RecordFile + ".old.new", skills.RecordFile + ".12",
	} {
		if skills.Scrap(name, skills.File) || skills.Scrap(name, skills.Link) {
			t.Errorf("%s is not scrap", name)
		}
	}
}

func TestDecide(t *testing.T) {
	const store, ours, mine = "store", "ours", "mine"
	links, copies := skills.Rules{Links: true}, skills.Rules{}
	forced := func(rules skills.Rules) skills.Rules { rules.Force = true; return rules }
	folder := func(mark string) skills.Found { return skills.Found{Kind: skills.Folder, Fingerprint: mark} }
	leave := skills.Decision{Action: skills.LeaveIt}
	keep := skills.Decision{Action: skills.KeepPersons}
	mark := skills.Decision{Action: skills.MarkAsOurs}
	put := func(verb skills.Verb) skills.Decision { return skills.Decision{Action: skills.Replace, Verb: verb} }
	for name, c := range map[string]struct {
		found skills.Found
		rules skills.Rules
		want  skills.Decision
	}{
		"the store itself, links":            {skills.Found{Kind: skills.Link, ShowsStore: true}, links, leave},
		"the store itself, copies, forced":   {skills.Found{Kind: skills.Folder, ShowsStore: true}, forced(copies), leave},
		"nothing, links":                     {skills.Found{}, links, put(skills.Linked)},
		"nothing, copies":                    {skills.Found{}, copies, put(skills.Copied)},
		"a link elsewhere, links":            {skills.Found{Kind: skills.Link}, links, put(skills.Replaced)},
		"a link elsewhere, copies":           {skills.Found{Kind: skills.Link}, copies, put(skills.Refreshed)},
		"what the store has, links":          {folder(store), links, put(skills.Replaced)},
		"what the store has, copies":         {folder(store), copies, mark},
		"what the store has, copies, forced": {folder(store), forced(copies), mark},
		"our older copy, links":              {folder(ours), links, put(skills.Replaced)},
		"our older copy, copies":             {folder(ours), copies, put(skills.Refreshed)},
		"a person's, links":                  {folder(mine), links, keep},
		"a person's, copies":                 {folder(mine), copies, keep},
		"a person's, links, forced":          {folder(mine), forced(links), put(skills.Replaced)},
		"a person's, copies, forced":         {folder(mine), forced(copies), put(skills.Refreshed)},
		"a file":                             {skills.Found{Kind: skills.File}, links, keep},
		"a file, forced":                     {skills.Found{Kind: skills.File}, forced(copies), put(skills.Refreshed)},
	} {
		if got := skills.Ours(ours).Decide(c.found, store, c.rules); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
	// A folder without a mark is a person's, also where no copy was recorded.
	if got := (skills.Entry{}).Decide(folder(""), "", copies); got != keep {
		t.Errorf("a folder without a mark: %+v", got)
	}
	if got := (skills.Entry{}).Decide(skills.Found{Kind: skills.File}, "", copies); got != keep {
		t.Errorf("a file where the entry has no mark: %+v", got)
	}
}

func TestLinkTargetStaysInsideTheUsersHome(t *testing.T) {
	if got := skills.LinkTarget("review"); got != "../../.agents/skills/review" {
		t.Errorf("the link says %s", got)
	}
}

func TestFingerprintOrder(t *testing.T) {
	files := []string{"SKILL.md", "b/Z.md", "B.md", "a b/x", "b/.DS_Store", "b-c.md", ".DS_Store"}
	want(t, "with case", skills.FingerprintOrder(files, false), []string{"B.md", "SKILL.md", "a b/x", "b/Z.md", "b-c.md"})
	want(t, "without case", skills.FingerprintOrder(files, true), []string{"a b/x", "b/Z.md", "b-c.md", "B.md", "SKILL.md"})
}
