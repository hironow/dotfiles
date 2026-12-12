package bump

import (
	"errors"
	"slices"
	"testing"
)

func TestSkillIsTheOnlyIrreversibleUpdate(t *testing.T) {
	for _, tc := range []struct {
		k    Kind
		want UpdateMode
	}{{Skill, AdvanceUpstreamHead}, {PiPackage, InstallWithRollback}, {Marketplace, InstallWithRollback}, {EGM, InstallWithRollback}} {
		if got := ModeFor(tc.k); got != tc.want {
			t.Errorf("%s mode=%v want %v", tc.k, got, tc.want)
		}
	}
}

func TestPreviewPlanDoesNotNeedUpstreamFacts(t *testing.T) {
	for _, tc := range []struct {
		it              Item
		version, target string
		noop            bool
		paths           []string
	}{
		{Item{Kind: EGM, Current: "v1"}, "v1", "v1", true, nil},
		{Item{Kind: EGM, Current: "v1"}, "v2", "v2", false, []string{ClaudePlugins, PiPackages, PiInstaller}},
		{Item{Kind: Skill}, "", "upstream HEAD", false, []string{SkillLock}},
		{Item{Kind: PiPackage, Name: "x", Source: "npm:x"}, "", "unpinned", false, nil},
	} {
		p, err := PlanPreview(tc.it, tc.version)
		if err != nil || p.Noop != tc.noop || p.To != tc.target || !slices.Equal(p.Paths, tc.paths) {
			t.Fatalf("%+v -> %+v, %v", tc, p, err)
		}
	}
	if _, err := PlanPreview(Item{Kind: Skill}, "v1"); !errors.Is(err, ErrSkillVersion) {
		t.Fatalf("versioned skill: %v", err)
	}
}
