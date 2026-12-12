package bump

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func TestInstallRequiresMainCheckout(t *testing.T) {
	if err := CheckInstallRoot(false); err != nil {
		t.Fatal(err)
	}
	if err := CheckInstallRoot(true); err == nil {
		t.Fatal("accepted a linked worktree as an installation root")
	}
}

func TestPiSourceAppendsThePinOnlyWhenOneExists(t *testing.T) {
	if got := PiSource("pi-subagents", ""); got != "npm:pi-subagents" {
		t.Fatalf("unpinned: %q", got)
	}
	if got := PiSource("pi-subagents", "0.88.1"); got != "npm:pi-subagents@0.88.1" {
		t.Fatalf("pinned: %q", got)
	}
}

func TestPlanBumpRewritesDeclarationsAndReportsErrors(t *testing.T) {
	it := Item{Kind: Marketplace, Repo: "o/r", Name: "r", Current: "v1"}
	files := map[string]string{ClaudePlugins: "\"o/r#v1\"\n"}
	res, out, err := PlanBump(it, Target{Version: "v2"}, files)
	if err != nil || !slices.Equal(res.Changed, []string{ClaudePlugins}) || !strings.Contains(out[ClaudePlugins], "o/r#v2") {
		t.Fatalf("plan: %+v out=%v err=%v", res, out, err)
	}
	if _, _, err := PlanBump(it, Target{Version: "v2"}, map[string]string{}); err == nil {
		t.Fatal("a missing old text must fail")
	}
	if _, _, err := PlanBump(Item{Kind: Skill}, Target{Version: "v1"}, files); !errors.Is(err, ErrSkillVersion) {
		t.Fatalf("versioned skill: %v", err)
	}
}

func TestVersionRowReportsNewerAndUnpinned(t *testing.T) {
	for _, tc := range []struct {
		name         string
		it           Item
		latest, note string
		lookupOK     bool
		wantCurrent  string
		wantNewer    bool
	}{
		{"pinned pi newer", Item{Kind: PiPackage, Name: "egm", Current: "0.1.1"}, "0.1.2", "", true, "0.1.1", true},
		{"pinned pi current", Item{Kind: PiPackage, Name: "egm", Current: "0.1.1"}, "0.1.1", "", true, "0.1.1", false},
		{"lookup failed", Item{Kind: PiPackage, Name: "egm", Current: "0.1.1"}, "0.1.2", "", false, "0.1.1", false},
		{"unpinned pi", Item{Kind: PiPackage, Name: "egm", Current: ""}, "0.1.2", "", true, "unpinned", false},
		{"unpinned skill stays empty", Item{Kind: Skill, Name: "grill", Current: ""}, "abc", "", true, "", true},
	} {
		r := VersionRow(tc.it, tc.latest, tc.note, tc.lookupOK)
		if r.Current != tc.wantCurrent || r.Newer != tc.wantNewer {
			t.Errorf("%s: current=%q newer=%t, want %q %t", tc.name, r.Current, r.Newer, tc.wantCurrent, tc.wantNewer)
		}
	}
}

func TestSkillRowReportsTheUpstreamState(t *testing.T) {
	const sha = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	const declared = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
	for _, tc := range []struct {
		name      string
		current   string
		sha       string
		found     bool
		note      string
		wantNote  string
		wantNewer bool
	}{
		{"moved upstream", declared, sha, true, "", "", true},
		{"at upstream", declared, declared, true, "", "", false},
		{"not found upstream", declared, "", false, "", "not found upstream", false},
		{"short declared hash", "abc123", sha, true, "", "declared hash is not a git tree SHA", false},
		{"note wins", declared, sha, true, "held by its owner", "held by its owner", false},
	} {
		r := SkillRow(Item{Kind: Skill, Name: "grill", Current: tc.current}, tc.sha, tc.found, tc.note)
		if r.Note != tc.wantNote || r.Newer != tc.wantNewer {
			t.Errorf("%s: note=%q newer=%t, want %q %t", tc.name, r.Note, r.Newer, tc.wantNote, tc.wantNewer)
		}
	}
}

func TestTableMarkAndAlreadyCurrent(t *testing.T) {
	if mark, ok := (Row{Kind: Skill}).TableMark(); mark != "" || !ok {
		t.Errorf("skill mark: %q %t", mark, ok)
	}
	if mark, ok := (Row{Kind: Marketplace}).TableMark(); mark != "" || ok {
		t.Errorf("marketplace mark: %q %t", mark, ok)
	}
	if mark, ok := (Row{Kind: Skill, Newer: true}).TableMark(); mark != "newer available" || ok {
		t.Errorf("newer mark: %q %t", mark, ok)
	}
	if mark, ok := (Row{Kind: Skill, Note: "held"}).TableMark(); mark != "held" || ok {
		t.Errorf("note mark: %q %t", mark, ok)
	}
	if !(Result{Item: Item{Kind: Marketplace}}).AlreadyCurrent() {
		t.Error("an unchanged marketplace row is already current")
	}
	if (Result{Item: Item{Kind: Marketplace}, Changed: []string{ClaudePlugins}}).AlreadyCurrent() {
		t.Error("a changed row is not already current")
	}
	if (Result{Item: Item{Kind: PiPackage}}).AlreadyCurrent() {
		t.Error("a pi package always needs its refresh step")
	}
}

func TestSkillResultMarksTheLockWhenTheHeadMoved(t *testing.T) {
	if got := SkillResult(Item{Current: "a"}, Item{Current: "b"}); !slices.Equal(got.Changed, []string{SkillLock}) {
		t.Errorf("moved: %v", got.Changed)
	}
	if got := SkillResult(Item{Current: "a"}, Item{Current: "a"}); len(got.Changed) != 0 {
		t.Errorf("unchanged: %v", got.Changed)
	}
}

func TestRollbackDecisions(t *testing.T) {
	if !KeepOnRollback("observed", "written") || KeepOnRollback("same", "same") {
		t.Fatal("keep only a declaration that changed while the bump ran")
	}
	if reinstall, err := ReinstallAfterRollback(nil, nil); reinstall || err != nil {
		t.Errorf("nothing kept or restored: %t %v", reinstall, err)
	}
	if reinstall, err := ReinstallAfterRollback(nil, []string{"b"}); !reinstall || err != nil {
		t.Errorf("restored without kept: %t %v", reinstall, err)
	}
	_, err := ReinstallAfterRollback([]string{"a"}, nil)
	if err == nil || !strings.Contains(err.Error(), "kept a") || !strings.Contains(err.Error(), "restored nothing else") {
		t.Errorf("kept: %v", err)
	}
}

func TestNeedsPluginManifestOnlyForUnpinnedLocal(t *testing.T) {
	if !NeedsPluginManifest("", true) {
		t.Error("an unpinned local plugin needs its manifest")
	}
	if NeedsPluginManifest("1.0", true) || NeedsPluginManifest("", false) {
		t.Error("a pinned or non-local plugin does not")
	}
}
