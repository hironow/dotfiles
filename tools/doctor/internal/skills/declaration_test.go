package skills_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
)

const other = "mattpocock/skills"

// from is a declared skill whose folder has its upstream name.
func from(source, folder string) skills.Record {
	return skills.Record{
		InstalledDir: folder, UpstreamName: folder, LockKey: folder, Source: source,
		SkillPath: "skills/" + folder + "/SKILL.md", SkillFolderHash: "deadbeef", ResolvedBy: "installed",
	}
}

func folders(records []skills.Record) []string {
	names := make([]string, 0, len(records))
	for _, record := range records {
		names = append(names, record.InstalledDir)
	}
	return names
}

func want(t *testing.T, what string, got, wanted []string) {
	t.Helper()
	if !slices.Equal(got, wanted) {
		t.Errorf("%s: got %q, want %q", what, got, wanted)
	}
}

const committed = `{
  "version": 1,
  "skills": [
    {
      "installed_dir": "a&b",
      "upstream_name": "b",
      "lock_key": "A <B>",
      "source": "example/skills",
      "skill_path": "skills/b/SKILL.md",
      "skill_folder_hash": "0123",
      "resolved_by": "installed"
    }
  ]
}
`

func TestTheDeclarationIsReadAndWrittenAsItIsCommitted(t *testing.T) {
	records, err := skills.ParseDeclaration([]byte(committed))
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].LockKey != "A <B>" || records[0].SkillFolderHash != "0123" {
		t.Errorf("read %+v", records)
	}
	text, err := skills.RenderDeclaration(records)
	if err != nil || string(text) != committed {
		t.Errorf("wrote %s (%v)", text, err)
	}
	if text, err = skills.RenderDeclaration(nil); err != nil || string(text) != "{\n  \"version\": 1,\n  \"skills\": []\n}\n" {
		t.Errorf("an empty declaration is %q (%v)", text, err)
	}
}

func TestADeclarationThatCannotBeTrustedIsRefused(t *testing.T) {
	for name, broken := range map[string]string{
		"no file":          "",
		"not JSON":         "{",
		"no skills":        `{"version": 1}`,
		"another field":    strings.Replace(committed, `"source"`, `"sauce"`, 1),
		"no folder":        strings.Replace(committed, `"a&b"`, `""`, 1),
		"a path up":        strings.Replace(committed, `"a&b"`, `"../x"`, 1),
		"a Windows path":   strings.Replace(committed, `"a&b"`, `"x\\y"`, 1),
		"a drive":          strings.Replace(committed, `"a&b"`, `"c:x"`, 1),
		"a hidden folder":  strings.Replace(committed, `"a&b"`, `".trash"`, 1),
		"no lock key":      strings.Replace(committed, `"A <B>"`, `""`, 1),
		"no source":        strings.Replace(committed, `"example/skills"`, `""`, 1),
		"no path upstream": strings.Replace(committed, `"skills/b/SKILL.md"`, `""`, 1),
	} {
		if records, err := skills.ParseDeclaration([]byte(broken)); err == nil {
			t.Errorf("%s: it was read as %+v", name, records)
		}
	}
}

func entry(key, source, path string) string {
	return `"` + key + `": {"source": "` + source + `", "sourceType": "github", "skillPath": "` + path + `", "skillFolderHash": "deadbeef"}`
}

func machineLock(t *testing.T, entries ...string) []skills.Installed {
	t.Helper()
	installed, err := skills.ParseMachineLock([]byte(`{"version": 3, "skills": {` + strings.Join(entries, ", ") + `}, "dismissed": {}}`))
	if err != nil {
		t.Fatal(err)
	}
	return installed
}

func TestAMachineWithoutALockHasInstalledNothing(t *testing.T) {
	if installed, err := skills.ParseMachineLock(nil); installed != nil || err != nil {
		t.Errorf("read %+v (%v)", installed, err)
	}
}

func TestALockThatIsNoneIsRefused(t *testing.T) {
	for _, broken := range []string{"", "{", "[]", `{"version": 3}`, `{"skills": []}`, `{"skills": null}`, `{"skills": {"a": 1}}`} {
		if installed, err := skills.ParseMachineLock([]byte(broken)); err == nil {
			t.Errorf("%q was read as %+v", broken, installed)
		}
	}
}

func TestNormalizeNamesTheFolderOfEverySkill(t *testing.T) {
	const apps = "modelcontextprotocol/ext-apps"
	display := entry("Create MCP App", apps, "plugins/mcp-apps/skills/create-mcp-app/SKILL.md")
	plain := entry("create-mcp-app", apps, "plugins/mcp-apps/skills/create-mcp-app/SKILL.md")
	for name, c := range map[string]struct {
		lock     []string
		store    []string
		folder   string
		upstream string
		key      string
		by       string
	}{
		"the key is the folder":        {[]string{entry("tdd", other, "skills/tdd/SKILL.md")}, []string{"tdd"}, "tdd", "tdd", "tdd", "installed"},
		"the key is a display name":    {[]string{display}, []string{"create-mcp-app"}, "create-mcp-app", "create-mcp-app", "Create MCP App", "skillPath"},
		"the CLI renamed the folder":   {[]string{entry("vercel-patterns", "v/skills", "skills/patterns/SKILL.md")}, []string{"vercel-patterns", "patterns"}, "vercel-patterns", "patterns", "vercel-patterns", "installed"},
		"registered twice, key second": {[]string{display, plain}, []string{"create-mcp-app"}, "create-mcp-app", "create-mcp-app", "create-mcp-app", "installed"},
		"registered twice, key first":  {[]string{plain, display}, []string{"create-mcp-app"}, "create-mcp-app", "create-mcp-app", "create-mcp-app", "installed"},
		"the skill is the repository":  {[]string{entry("Solo", other, "SKILL.md")}, []string{"SKILL.md"}, "SKILL.md", "SKILL.md", "Solo", "skillPath"},
	} {
		t.Run(name, func(t *testing.T) {
			store := map[string]bool{}
			for _, folder := range c.store {
				store[folder] = true
			}
			records, notes := skills.Normalize(machineLock(t, c.lock...), store)
			if len(records) != 1 || len(notes) != 0 {
				t.Fatalf("got %+v and %q", records, notes)
			}
			got := records[0]
			if got.InstalledDir != c.folder || got.UpstreamName != c.upstream || got.LockKey != c.key || got.ResolvedBy != c.by {
				t.Errorf("got %+v", got)
			}
		})
	}
}

func TestTheFirstOfTwoEqualRegistrationsCounts(t *testing.T) {
	first, second := entry("One Name", other, "a/x/SKILL.md"), entry("Another Name", other, "b/x/SKILL.md")
	for _, c := range []struct {
		lock []string
		key  string
	}{{[]string{first, second}, "One Name"}, {[]string{second, first}, "Another Name"}} {
		records, _ := skills.Normalize(machineLock(t, c.lock...), map[string]bool{"x": true})
		if len(records) != 1 || records[0].LockKey != c.key {
			t.Errorf("%s did not count: %+v", c.key, records)
		}
	}
}

func TestOursWinsAFolderInEitherOrder(t *testing.T) {
	theirs, ours := entry("review", other, "skills/engineering/review/SKILL.md"), entry("review (self)", skills.SelfSource, "review/SKILL.md")
	for _, lock := range [][]string{{theirs, ours}, {ours, theirs}} {
		records, notes := skills.Normalize(machineLock(t, lock...), map[string]bool{"review": true})
		if len(records) != 1 || records[0].Source != skills.SelfSource {
			t.Errorf("got %+v", records)
		}
		if lock[0] == theirs {
			want(t, "the note", notes, []string{"⚠️  review: hironow/skills wins over mattpocock/skills"})
		}
	}
}

func TestNormalizeSortsAndLeavesOutWhatHasNoFolder(t *testing.T) {
	records, notes := skills.Normalize(machineLock(t, entry("b", other, "b/SKILL.md"), entry("ghost", other, "skills/ghost/SKILL.md"), entry("a", other, "a/SKILL.md")),
		map[string]bool{"a": true, "b": true})
	want(t, "the records", folders(records), []string{"a", "b"})
	want(t, "the notes", notes, []string{"⚠️  skipping unresolved lock entry: 'ghost'"})
}

func TestCollisionsNameOursThatAnotherSourceTakes(t *testing.T) {
	renamed := from(other, "mp-zoom-out")
	renamed.UpstreamName = "zoom-out"
	for name, c := range map[string]struct {
		records []skills.Record
		taken   []string
	}{
		"by its folder":        {[]skills.Record{from(skills.SelfSource, "review"), from(other, "review")}, []string{"review"}},
		"by its upstream name": {[]skills.Record{renamed, from(skills.SelfSource, "zoom-out")}, []string{"zoom-out"}},
		"none":                 {[]skills.Record{from(skills.SelfSource, "review"), from(other, "tdd")}, nil},
		"two others":           {[]skills.Record{from(other, "review"), from("x/y", "review")}, nil},
		"twice ours":           {[]skills.Record{from(skills.SelfSource, "review"), from(skills.SelfSource, "review")}, nil},
	} {
		want(t, name, skills.Collisions(c.records), c.taken)
	}
}

func TestDroppedSelfNamesOursThatAreGoneOrCameFromElsewhere(t *testing.T) {
	before := []skills.Record{from(skills.SelfSource, "zoom-out"), from(skills.SelfSource, "review"), from(other, "tdd")}
	want(t, "gone and taken", skills.DroppedSelf(before, []skills.Record{from(other, "review")}), []string{"review", "zoom-out"})
	want(t, "the same", skills.DroppedSelf(before, before), nil)
}

func TestWithholdLeavesOutPrivateSourcesAndNamesTheUnconfirmed(t *testing.T) {
	records := []skills.Record{from("e/public", "a"), from("e/private", "b"), from("e/unknown", "c"), from("e/unknown", "d"), from("e/never-asked", "e")}
	declared, private, unconfirmed := skills.Withhold(records, map[string]skills.Visibility{
		"e/public": skills.VisibilityOf("false\n"), "e/private": skills.VisibilityOf("true\n"), "e/unknown": skills.VisibilityOf("null"),
	})
	want(t, "declared", folders(declared), []string{"a"})
	want(t, "private", private, []string{"b"})
	want(t, "unconfirmed", unconfirmed, []string{"e/never-asked", "e/unknown"})
	if skills.VisibilityOf("") != skills.Unconfirmed {
		t.Error("no answer is no visibility")
	}
}

func TestCountsAndSources(t *testing.T) {
	records := []skills.Record{from(skills.SelfSource, "a"), from(other, "b"), from(skills.SelfSource, "c")}
	if got := skills.CountOurs(records); got != 2 {
		t.Errorf("%d of ours", got)
	}
	want(t, "the sources", skills.Sources(records), []string{skills.SelfSource, other})
}
