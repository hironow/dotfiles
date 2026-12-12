package bump

import (
	"slices"
	"testing"
)

func TestMachinePlans(t *testing.T) {
	for _, tc := range []struct {
		k                         Kind
		pin                       string
		baseline, install, verify []Action
		stop                      bool
	}{
		{Marketplace, "v1", []Action{CheckClaude}, []Action{InstallClaude}, []Action{CheckClaude}, false},
		{EGM, "v1", []Action{CheckClaude, CheckEGMBundle, CheckCodexAgy, CheckPiDeclarations}, []Action{InstallPi, InstallCodexAgy, InstallClaude}, []Action{CheckClaude, CheckEGMBundle, CheckCodexAgy}, false},
		{PiPackage, "", []Action{CheckPiDeclarations}, []Action{InstallPi, RefreshPi}, []Action{CheckPiSource}, true},
		{PiPackage, "1.0", []Action{CheckPiDeclarations}, []Action{InstallPi}, []Action{CheckPiSource}, true},
		{Skill, "", nil, []Action{InstallSkill}, nil, false},
	} {
		plans := MachinePlans(tc.k, tc.pin)
		if !slices.Equal(plans.Install.Actions, tc.install) || !slices.Equal(plans.Verify.Actions, tc.verify) || !slices.Equal(plans.Baseline.Actions, tc.baseline) || plans.Install.StopOnError != tc.stop || plans.Verify.StopOnError || plans.Baseline.StopOnError {
			t.Errorf("%+v -> %+v", tc, plans)
		}
	}
}
