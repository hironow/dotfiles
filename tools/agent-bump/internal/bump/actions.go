package bump

// Action identifies an installer or verifier, not a shell command.
type Action int

const (
	CheckClaude Action = iota
	CheckEGMBundle
	CheckCodexAgy
	CheckPiDeclarations
	InstallPi
	InstallCodexAgy
	InstallClaude
	RefreshPi
	CheckPiSource
	InstallSkill
)

type (
	Steps struct {
		Actions     []Action
		StopOnError bool
	}
	MachinePlan struct{ Baseline, Install, Verify Steps }
)

func MachinePlans(kind Kind, pin string) MachinePlan {
	var p MachinePlan
	switch kind {
	case Marketplace:
		p.Baseline.Actions = []Action{CheckClaude}
		p.Install.Actions = []Action{InstallClaude}
		p.Verify.Actions = []Action{CheckClaude}
	case EGM:
		p.Baseline.Actions = []Action{CheckClaude, CheckEGMBundle, CheckCodexAgy, CheckPiDeclarations}
		p.Install.Actions = []Action{InstallPi, InstallCodexAgy, InstallClaude}
		p.Verify.Actions = []Action{CheckClaude, CheckEGMBundle, CheckCodexAgy}
	case PiPackage:
		p.Baseline.Actions = []Action{CheckPiDeclarations}
		p.Install = Steps{Actions: []Action{InstallPi}, StopOnError: true}
		if pin == "" {
			p.Install.Actions = append(p.Install.Actions, RefreshPi)
		}
		p.Verify.Actions = []Action{CheckPiSource}
	case Skill:
		p.Install.Actions = []Action{InstallSkill}
	}
	return p
}

func PiSource(name, pin string) string {
	s := "npm:" + name
	if pin != "" {
		s += "@" + pin
	}
	return s
}
