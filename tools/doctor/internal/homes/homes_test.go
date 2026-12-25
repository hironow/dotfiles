package homes_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
)

func TestParseReadsTheHomesInOrder(t *testing.T) {
	declared, err := homes.Parse([]byte(`{"homes": [
		{"key": "w", "folder": ".claude-work", "kind": "claude", "skills": true},
		{"key": "p", "folder": ".claude", "kind": "claude", "skills": false},
		{"key": "g", "folder": ".gemini", "kind": "gemini", "skills": true},
		{"key": "c", "folder": ".codex", "kind": "codex", "skills": true}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := homes.WithSkills(declared); !slices.Equal(got, []string{".claude-work", ".gemini", ".codex"}) {
		t.Errorf("the homes with skills are %q", got)
	}
	wantList(t, "the Claude homes", homes.Of(declared, homes.Claude), []string{".claude-work", ".claude"})
	wantList(t, "the Codex homes", homes.Of(declared, homes.Codex), []string{".codex"})
	wantList(t, "the Gemini homes", homes.Of(declared, homes.Gemini), []string{".gemini"})
}

func TestADeclarationNamesTheFoldersOfOneKind(t *testing.T) {
	const declaration = `{"homes": [{"key": "p", "folder": ".claude", "kind": "claude", "skills": true}, {"key": "x", "folder": ".codex", "kind": "codex", "skills": true}]}`
	folders, err := homes.Declared([]byte(declaration), homes.Claude)
	if err != nil {
		t.Fatal(err)
	}
	wantList(t, "the Claude homes", folders, []string{".claude"})
	if _, err := homes.Declared([]byte("{}"), homes.Claude); err == nil || !strings.HasPrefix(err.Error(), "cannot read "+homes.Declaration+": ") {
		t.Errorf("a broken declaration: %v", err)
	}
}

func TestParseRefusesWhatWouldBeNoHomeWithoutAWord(t *testing.T) {
	const good = `{"key": "p", "folder": ".claude", "kind": "claude", "skills": true}`
	for name, broken := range map[string]string{
		"no file":        ``,
		"no list":        `{}`,
		"an empty list":  `{"homes": []}`,
		"no key":         `{"homes": [{"folder": ".claude", "kind": "claude", "skills": true}]}`,
		"no skills":      `{"homes": [{"key": "p", "folder": ".claude", "kind": "claude"}]}`,
		"no folder":      `{"homes": [{"key": "p", "kind": "claude", "skills": true}]}`,
		"a plain folder": `{"homes": [{"key": "p", "folder": "claude", "kind": "claude", "skills": true}]}`,
		"the home above": `{"homes": [{"key": "p", "folder": "..", "kind": "claude", "skills": true}]}`,
		"a path":         `{"homes": [{"key": "p", "folder": "./x", "kind": "claude", "skills": true}]}`,
		"a Windows path": `{"homes": [{"key": "p", "folder": ".x\\y", "kind": "claude", "skills": true}]}`,
		"no such kind":   `{"homes": [{"key": "p", "folder": ".x", "kind": "cursor", "skills": true}]}`,
		"a key twice":    `{"homes": [` + good + `,` + good + `]}`,
	} {
		if declared, err := homes.Parse([]byte(broken)); err == nil {
			t.Errorf("%s was read as %+v", name, declared)
		}
	}
}
