package skills

import (
	"slices"
	"testing"
)

func TestParseLock(t *testing.T) {
	global := `{"version":3,"skills":{"pdf":{"source":"anthropics/skills","sourceType":"github","sourceUrl":"https://github.com/anthropics/skills.git","skillFolderHash":"x"}},"dismissed":{}}`
	entries, err := ParseLock("/h/.agents/.skill-lock.json", []byte(global))
	want := []LockEntry{{Lock: "/h/.agents/.skill-lock.json", Name: "pdf", Source: "anthropics/skills", SourceType: "github", SourceURL: "https://github.com/anthropics/skills.git"}}
	if err != nil || !slices.Equal(entries, want) {
		t.Errorf("got %+v, %v", entries, err)
	}
	if entries, err := ParseLock("/p/skills-lock.json", []byte(`{"version":1,"skills":{}}`)); err != nil || len(entries) != 0 {
		t.Errorf("empty lock: %v, %v", entries, err)
	}
	if _, err := ParseLock("/p/skills-lock.json", []byte(`{"skills":`)); err == nil {
		t.Error("a broken lock was accepted")
	}
}

func TestInstalledDir(t *testing.T) {
	dirs := []string{"/h/.agents/skills/pdf", "/h/.agents/skills/release", "/p/.agents/skills/a", "/p/.claude/skills/b", "/h/other/pdf"}
	for name, tc := range map[string]struct {
		lock, skill, want string
	}{
		"global":                             {"/h/.agents/.skill-lock.json", "pdf", "/h/.agents/skills/pdf"},
		"global, folder in another case":     {"/h/.agents/.skill-lock.json", "Release", "/h/.agents/skills/release"},
		"global lock under XDG_STATE_HOME":   {"/h/.local/state/skills/.skill-lock.json", "pdf", "/h/.agents/skills/pdf"},
		"project":                            {"/p/skills-lock.json", "a", "/p/.agents/skills/a"},
		"project, only the Claude folder":    {"/p/skills-lock.json", "b", "/p/.claude/skills/b"},
		"a link to a folder elsewhere":       {"/p/skills-lock.json", "Linked One", "/h/other/pdf"},
		"a link to what was not found":       {"/p/skills-lock.json", "lost", ""},
		"recorded but not installed":         {"/p/skills-lock.json", "gone", ""},
		"a name that would leave the folder": {"/p/skills-lock.json", "../../../h/other/pdf", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := InstalledDir(LockEntry{Lock: tc.lock, Name: tc.skill}, "/h", dirs, map[string]string{"/p/.agents/skills/linked-one": "/h/other/pdf", "/p/.agents/skills/lost": "/not/found"})
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestRepository(t *testing.T) {
	for name, tc := range map[string]struct {
		entry LockEntry
		want  string
	}{
		"github":                   {LockEntry{Source: "google/skills", SourceType: "github"}, "google/skills"},
		"another kind of source":   {LockEntry{Source: "google/skills", SourceType: "well-known"}, ""},
		"an option, not a name":    {LockEntry{Source: "--upload-pack=x/y", SourceType: "github"}, ""},
		"a path that leaves":       {LockEntry{Source: "a/..", SourceType: "github"}, ""},
		"more than owner and name": {LockEntry{Source: "a/b/c", SourceType: "github"}, ""},
	} {
		if got := tc.entry.Repository(); got != tc.want {
			t.Errorf("%s: got %q, want %q", name, got, tc.want)
		}
	}
}
