// Package homeplan decides what a sync, an install, or an uninstall does to
// one home: which registration it gets, where its stable link points, and
// whether it is marked as uninstalled.
package homeplan

import (
	"slices"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/codexpolicy"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/hookown"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
)

// Operation is what the person asked for.
type Operation string

const (
	Sync      Operation = "sync"
	Install   Operation = "install"
	Uninstall Operation = "uninstall"
)

// Action is what a plan does to its home.
type Action string

const (
	// Nothing leaves a home that is as it should be.
	Nothing Action = "nothing"
	// Link points the stable link at another release, and changes no registration.
	Link Action = "link"
	// Register writes agent-hook's registration.
	Register Action = "register"
	// Installed registers agent-hook in a home that was uninstalled.
	Installed Action = "install"
	// Unregister goes back to the scripts and marks the home.
	Unregister Action = "unregister"
	// Uninstalled keeps a marked home on its scripts.
	Uninstalled Action = "uninstalled"
	// Keep leaves a wired home as it is, because there is no release to give it.
	Keep Action = "keep"
	// Scripts registers the scripts, because there is no release.
	Scripts Action = "scripts"
	// Stop writes nothing.
	Stop Action = "stop"
)

// Facts is what was read of one home, and what it can be given.
type Facts struct {
	Operation Operation
	Key       string
	Home      hookown.Home
	// File is the home's registration file. Absent means there is none,
	// and File reads as an empty object.
	File   registrationfile.File
	Absent bool
	// Target is what the stable link points at, empty when there is none.
	Target string
	Marked bool
	// Release is the release a sync offers, and Rendered the registration
	// it renders for this home. Without one of them, Reason says why.
	Release  string
	Rendered registrationfile.Hooks
	Reason   string
	// Scripts is the scripts' registration, when HasScripts.
	Scripts    registrationfile.Hooks
	HasScripts bool
	// ShellReason says why Codex's shell cannot run agent-hook, empty when it can.
	ShellReason string
	// OlderGuards keeps Codex's registered guards with another declaration
	// beside this release's, and Everything registers all of the render for
	// Codex, not the guards alone. Claude has no trust to wait for: its home
	// always gets the whole render, in place of an older one.
	OlderGuards, Everything bool
}

// Plan is what to do to one home.
type Plan struct {
	Action Action
	Reason string
	// File is what the registration file becomes, when Writes.
	File   registrationfile.File
	Writes bool
	Target string
	Marked bool
}

// Changes reports whether the plan writes anything.
func (p Plan) Changes(facts Facts) bool {
	return p.Writes || p.Target != facts.Target || p.Marked != facts.Marked
}

// Of is the plan of a home.
func Of(facts Facts) Plan {
	if facts.Home.Harness == hookown.Codex {
		return codex(facts)
	}
	return claude(facts)
}

func (f Facts) ready() bool { return f.Release != "" && len(f.Rendered) > 0 }

// stop leaves the home as it is.
func (f Facts) stop(reason string) Plan {
	return Plan{Action: Stop, Reason: reason, Target: f.Target, Marked: f.Marked}
}

func claude(facts Facts) Plan {
	owned := ownedByUs(facts.Home, facts.File.Hooks())
	wired := slices.ContainsFunc(owned, func(e registrationfile.Event) bool {
		return slices.ContainsFunc(e.Groups, func(g registrationfile.Group) bool {
			return facts.Home.OwnerOf(g) != hookown.Scripts
		})
	})
	action, reason := claudeAction(facts, owned, wired)
	plan := Plan{Action: action, Reason: reason, Target: facts.Target, Marked: facts.Marked}
	switch action {
	case Register, Installed:
		plan.Target, plan.Marked = facts.Release, false
		return plan.register(facts, claudeHooks(facts, facts.Rendered))
	case Link:
		plan.Target = facts.Release
	case Unregister:
		if wired && !facts.HasScripts {
			return facts.stop("missing scripts fragment; cannot uninstall")
		}
		plan.Marked = true
		return plan.scripts(facts)
	case Scripts, Uninstalled:
		return plan.scripts(facts)
	}
	return plan
}

func claudeAction(facts Facts, owned registrationfile.Hooks, wired bool) (Action, string) {
	switch {
	case facts.Operation == Uninstall && facts.Marked && !wired:
		return Nothing, ""
	case facts.Operation == Uninstall:
		return Unregister, ""
	case facts.Operation == Install && !facts.ready():
		return Stop, "no release: " + facts.Reason
	case facts.Operation == Install && facts.Marked:
		return Installed, ""
	case facts.Marked && wired:
		return Stop, "uninstalled, yet wired; run just agent-hooks-uninstall " + facts.Key + " or just agent-hooks-install " + facts.Key
	case facts.Marked:
		return Uninstalled, ""
	case facts.ready() && (!owned.Equal(facts.Rendered) || hasRetired(facts.Home, facts.File.Hooks())):
		return Register, ""
	case facts.ready() && facts.Target != facts.Release:
		return Link, ""
	case facts.ready():
		return Nothing, ""
	case wired && facts.Target == "":
		return Keep, facts.Reason + "; every hook of " + facts.Key + " blocks until a release is ready or the home is uninstalled"
	case wired:
		return Keep, facts.Reason
	default:
		return Scripts, facts.Reason
	}
}

func (p Plan) scripts(facts Facts) Plan {
	if !facts.HasScripts {
		return p
	}
	return p.register(facts, claudeHooks(facts, facts.Scripts))
}

func (p Plan) register(facts Facts, hooks registrationfile.Hooks) Plan {
	p.File = facts.File.WithHooks(hooks)
	p.Writes = !p.File.Equal(facts.File)
	return p
}

// claudeHooks is the user's groups, and then the desired ones. Claude runs
// every group that matches, wherever it stands.
func claudeHooks(facts Facts, desired registrationfile.Hooks) registrationfile.Hooks {
	hooks := facts.File.Hooks()
	for _, event := range hooks {
		users := slices.DeleteFunc(slices.Clone(event.Groups), func(g registrationfile.Group) bool {
			return facts.Home.OwnerOf(g) != hookown.Person
		})
		hooks = hooks.With(event.Name, append(users, desired.Of(event.Name)...))
	}
	for _, event := range desired {
		if hooks.Of(event.Name) == nil {
			hooks = hooks.With(event.Name, event.Groups)
		}
	}
	return slices.DeleteFunc(slices.Clone(hooks), func(e registrationfile.Event) bool { return len(e.Groups) == 0 })
}

// ownedByUs are the groups that a sync replaces, by event.
func ownedByUs(home hookown.Home, hooks registrationfile.Hooks) registrationfile.Hooks {
	var owned registrationfile.Hooks
	for _, event := range hooks {
		groups := slices.DeleteFunc(slices.Clone(event.Groups), func(g registrationfile.Group) bool {
			owner := home.OwnerOf(g)
			return owner == hookown.Person || owner == hookown.Retired
		})
		if len(groups) > 0 {
			owned = append(owned, registrationfile.Event{Name: event.Name, Groups: groups})
		}
	}
	return owned
}

func hasRetired(home hookown.Home, hooks registrationfile.Hooks) bool {
	return len(codexpolicy.OwnedBy(home, hooks, hookown.Retired)) > 0
}

// RenderProblem says why a render cannot be this home's registration, or ""
// when it can: it holds groups, and every one is agent-hook's here, so the
// next sync finds them again.
func RenderProblem(home hookown.Home, rendered registrationfile.Hooks) string {
	if len(rendered) == 0 {
		return "render did not provide hook blocks"
	}
	for _, event := range rendered {
		for _, group := range event.Groups {
			if home.OwnerOf(group) != hookown.AgentHook {
				return "render contains handlers not owned by this home"
			}
		}
	}
	return ""
}

func codex(facts Facts) Plan {
	if !facts.HasScripts {
		return facts.stop("missing scripts fragment")
	}
	guards := codexpolicy.Guards(facts.Rendered)
	missing := codexMissing(facts, guards)
	unready := missing
	if unready == "" {
		unready = facts.ShellReason
	}
	if facts.Operation == Install && unready != "" {
		return facts.stop(installReason(facts, missing))
	}
	before := facts.File.Hooks()
	existing := codexpolicy.OwnedBy(facts.Home, before, hookown.AgentHook)
	wanted := guards
	if facts.Everything {
		wanted = facts.Rendered
	}
	if facts.OlderGuards {
		wanted = codexpolicy.WithOlderGuards(wanted, existing)
	}
	plan := Plan{Target: facts.Target, Marked: facts.Marked}
	switch {
	case facts.Operation == Uninstall || (facts.Marked && facts.Operation == Sync):
		plan.Action, plan.Marked, wanted = Unregister, true, nil
	case unready == "" && facts.Operation == Install:
		plan.Action, plan.Marked, plan.Target = Installed, false, facts.Release
	case unready == "":
		plan.Action, plan.Target = Register, facts.Release
	case len(existing) > 0:
		plan.Action, plan.Reason, wanted = Keep, unready, existing
	default:
		plan.Action, plan.Reason, wanted = Scripts, unready, nil
	}
	hooks, err := codexpolicy.Place(facts.Home, before, facts.Scripts, wanted)
	if err != nil {
		return facts.stop("placement: " + err.Error())
	}
	plan.File = facts.File.WithHooks(hooks)
	plan.Writes = facts.Absent || !plan.File.Equal(facts.File)
	return plan.named(facts)
}

// named gives a plan that writes no file the action that says so.
func (p Plan) named(facts Facts) Plan {
	switch {
	case p.Writes:
	case p.Action == Unregister && facts.Marked:
		p.Action = Uninstalled
	case (p.Action == Register || p.Action == Installed) && p.Marked == facts.Marked:
		p.Action = Nothing
		if p.Target != facts.Target {
			p.Action = Link
		}
	}
	return p
}

// codexMissing says why there is no release for Codex, or "".
func codexMissing(facts Facts, guards registrationfile.Hooks) string {
	switch {
	case !facts.ready() && facts.Reason != "":
		return facts.Reason
	case !facts.ready():
		return "no release"
	default:
		return codexpolicy.GuardsProblem(guards)
	}
}

func installReason(facts Facts, missing string) string {
	switch {
	case missing == "":
		return facts.ShellReason
	case len(missing) >= len("no release") && missing[:len("no release")] == "no release":
		return missing
	default:
		return "no release: " + missing
	}
}
