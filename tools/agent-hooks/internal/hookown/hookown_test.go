package hookown_test

import (
	"bytes"
	_ "embed"
	"slices"
	"testing"

	"github.com/goccy/go-json/jsontext"
	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/hookown"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/rendercorpus"
)

//go:embed testdata/owner-cases.json
var ownerCases []byte

type home struct {
	Harness    hookown.Harness `json:"harness"`
	Directory  string          `json:"directory"`
	ThirdParty []string        `json:"third_party"`
}

func (h home) value() hookown.Home {
	return hookown.Home{Harness: h.Harness, Directory: h.Directory, ThirdParty: h.ThirdParty}
}

func groupOf(t *testing.T, text jsontext.Value) registrationfile.Group {
	t.Helper()
	file, err := registrationfile.Parse([]byte(`{"hooks":{"PreToolUse":[` + string(text) + `]}}`))
	if err != nil {
		t.Fatal(err)
	}
	return file.Hooks().Of("PreToolUse")[0]
}

// sync's own rule (scripts/sync_agents.py) reads the same table.
func TestOwnerOfFollowsTheSharedCases(t *testing.T) {
	var table struct {
		About string          `json:"about"`
		Homes map[string]home `json:"homes"`
		Cases []struct {
			Name  string         `json:"name"`
			Home  string         `json:"home"`
			Group jsontext.Value `json:"group"`
			Owner hookown.Owner  `json:"owner"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(ownerCases, &table, json.RejectUnknownMembers(true)); err != nil || len(table.Cases) == 0 {
		t.Fatalf("owner cases: %v", err)
	}
	for _, c := range table.Cases {
		t.Run(c.Home+"/"+c.Name, func(t *testing.T) {
			if got := table.Homes[c.Home].value().OwnerOf(groupOf(t, c.Group)); got != c.Owner {
				t.Errorf("owner %q, want %q", got, c.Owner)
			}
		})
	}
}

// What the renderer writes for a stable link is agent-hook's, in the home of
// the harness it was written for only.
func TestARenderedGroupIsAgentHooksForItsHarness(t *testing.T) {
	corpus, err := rendercorpus.Generate()
	if err != nil {
		t.Fatal(err)
	}
	seen := map[hookown.Harness]int{}
	for line := range bytes.Lines(corpus) {
		var entry rendercorpus.Entry
		if err := json.Unmarshal(line, &entry); err != nil {
			t.Fatal(err)
		}
		if entry.Exit != 0 {
			continue
		}
		file, err := registrationfile.Parse([]byte(entry.Stdout))
		if err != nil {
			t.Fatalf("%s: %v", entry.Case, err)
		}
		for _, harness := range []hookown.Harness{hookown.Claude, hookown.Codex} {
			want := hookown.Person
			if entry.Args[slices.Index(entry.Args, "--harness")+1] == string(harness) {
				want = hookown.AgentHook
			}
			for _, event := range file.Hooks() {
				for _, group := range event.Groups {
					if got := (hookown.Home{Harness: harness, Directory: "/h"}).OwnerOf(group); got != want {
						t.Errorf("%s: owner %q in a %s home, want %q", entry.Case, got, harness, want)
					}
					seen[harness]++
				}
			}
		}
	}
	if seen[hookown.Claude] == 0 || seen[hookown.Codex] == 0 {
		t.Fatalf("no rendered group was read: %v", seen)
	}
}
