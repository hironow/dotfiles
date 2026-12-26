package skills_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
)

func TestRestorePutsOursLastAndKeepsTheOrder(t *testing.T) {
	records := []skills.Record{from(skills.SelfSource, "b"), from(other, "d"), from(skills.SelfSource, "a"), from(other, "c")}
	want(t, "the order", folders(skills.RestoreOrder(records)), []string{"d", "c", "b", "a"})
	want(t, "the declaration", folders(records), []string{"b", "d", "a", "c"})
}

func TestToInstallListsWhatIsMissingAndOursFromElsewhere(t *testing.T) {
	declared := []skills.Record{
		from(skills.SelfSource, "missing"), from(skills.SelfSource, "right"), from(skills.SelfSource, "shadowed"),
		from(skills.SelfSource, "unregistered"), from(skills.SelfSource, "renamed"), from(other, "theirs"), from(other, "gone"),
	}
	installed := machineLock(t,
		entry("right", skills.SelfSource, "right/SKILL.md"),
		entry("shadowed", other, "skills/shadowed/SKILL.md"),
		entry("Renamed Skill", skills.SelfSource, "renamed/SKILL.md"),
		entry("Renamed Again", other, "renamed/SKILL.md"),
		entry("theirs", "someone/else", "skills/theirs/SKILL.md"),
	)
	store := map[string]bool{"right": true, "shadowed": true, "unregistered": true, "renamed": true, "theirs": true}
	want(t, "to install", folders(skills.ToInstall(declared, installed, store)), []string{"gone", "missing", "shadowed", "unregistered"})
}

func TestInstalledHashFindsASkillByItsKeyThenByItsPlace(t *testing.T) {
	const lock = `{"skills": {
		"Display": {"source": "e/one", "skillPath": "skills/a/SKILL.md", "skillFolderHash": "by place"},
		"wrong":   {"source": "e/two", "skillPath": "skills/a/SKILL.md", "skillFolderHash": "another source"},
		"b":       {"source": "e/one", "skillPath": "skills/b/SKILL.md", "skillFolderHash": "by key"}}}`
	installed, err := skills.ParseMachineLock([]byte(lock))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		record skills.Record
		hash   string
	}{
		{from("e/one", "a"), "by place"}, {from("e/one", "b"), "by key"}, {from("e/one", "c"), ""}, {from("e/three", "a"), ""},
	} {
		if got := skills.InstalledHash(installed, c.record); got != c.hash {
			t.Errorf("%s/%s: %q, want %q", c.record.Source, c.record.InstalledDir, got, c.hash)
		}
	}
}

func TestFromElsewhereComparesTheSourceOfTheSameKey(t *testing.T) {
	installed := machineLock(t, entry("same", other, "skills/same/SKILL.md"), entry("taken", "someone/else", "skills/taken/SKILL.md"))
	for folder, wanted := range map[string]bool{"same": false, "taken": true, "unregistered": false} {
		if got := skills.FromElsewhere(installed, from(other, folder)); got != wanted {
			t.Errorf("%s: %v, want %v", folder, got, wanted)
		}
	}
}

func TestWithHashMovesOneSkillOnly(t *testing.T) {
	records := []skills.Record{from(other, "a"), from(other, "b")}
	changed := skills.WithHash(records, records[1], "c0ffee")
	if changed[0].SkillFolderHash != "deadbeef" || changed[1].SkillFolderHash != "c0ffee" || records[1].SkillFolderHash != "deadbeef" {
		t.Errorf("%+v from %+v", changed, records)
	}
}

func TestMovementTo(t *testing.T) {
	for hash, wanted := range map[string]skills.Movement{"": skills.NotUpdated, "deadbeef": skills.AlreadyNewest, "c0ffee": skills.Moved} {
		if got := from(other, "a").MovementTo(hash); got != wanted {
			t.Errorf("%q: %v, want %v", hash, got, wanted)
		}
	}
	// A skill declared without a hash has not moved to nothing.
	if got := (skills.Record{}).MovementTo(""); got != skills.NotUpdated {
		t.Errorf("no hash: %v", got)
	}
}

func TestFindLooksUpTheFolder(t *testing.T) {
	record := from(other, "folder")
	record.LockKey = "key"
	if _, found := skills.Find([]skills.Record{record}, "key"); found {
		t.Error("a lock key is no folder")
	}
	if got, found := skills.Find([]skills.Record{record}, "folder"); !found || got != record {
		t.Errorf("%+v %v", got, found)
	}
}

func TestTheVersionOfTheCliIsOneWord(t *testing.T) {
	if cli, err := skills.ParseCliVersion("1.2.3\n"); err != nil || cli.Version != "1.2.3" {
		t.Errorf("%+v %v", cli, err)
	}
	for _, broken := range []string{"", "\n", "1.2.3 beta", "1.2.3\n1.2.4\n"} {
		if cli, err := skills.ParseCliVersion(broken); err == nil {
			t.Errorf("%q was read as %+v", broken, cli)
		}
	}
}

func TestTheCallsOfTheSkillsCli(t *testing.T) {
	cli := skills.Cli{Version: "1.2.3"}
	nested := from("vercel-labs/ui", "ui-sdk")
	nested.SkillPath, nested.LockKey = "packages/core/skills/ui-sdk/SKILL.md", "UI SDK"
	again, source := cli.AddFromFolder(nested)
	for name, c := range map[string]struct{ got, want []string }{
		"add":             {cli.Add(nested), []string{"bunx", "skills@1.2.3", "add", "vercel-labs/ui", "-g", "-s", "UI SDK", "-y", "-a", "universal"}},
		"add from folder": {again, []string{"bunx", "skills@1.2.3", "add", "vercel-labs/ui/packages/core/skills", "-g", "-s", "UI SDK", "-y", "-a", "universal"}},
		"update all":      {cli.UpdateAll(), []string{"bunx", "skills@1.2.3", "update", "-g", "-y"}},
		"update one":      {cli.UpdateOne(nested), []string{"bunx", "skills@1.2.3", "update", "UI SDK", "-g", "-y"}},
	} {
		want(t, name, c.got, c.want)
	}
	if source != "vercel-labs/ui/packages/core/skills" {
		t.Errorf("the source is %q", source)
	}
	for _, root := range []string{"zoom-out/SKILL.md", "SKILL.md", "/zoom-out/SKILL.md"} {
		nested.SkillPath = root
		if again, source := cli.AddFromFolder(nested); again != nil || source != "" {
			t.Errorf("%s has a second try: %s", root, strings.Join(again, " "))
		}
	}
}
