// Package codexpolicy places hook groups in Codex's hooks.json. Codex keys
// its trust by a group's position and a hash of its declaration, so a group
// that is still wanted never moves, and a group that is not keeps its place,
// emptied.
package codexpolicy

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/hookown"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
)

// guard is a guard in a rendered command. After its name comes ` ||` in the
// sh form, and `;` in the PowerShell form.
func guard() *regexp.Regexp {
	return regexp.MustCompile(`--hook (files-guard|secrets-guard|command-guard)(?:[\s;]|$)`)
}

// Guards are the render's groups whose every handler runs one of the three
// guards, in the render's order. A home that keeps its scripts gets no other
// group (rtk, the formatter) of the render.
func Guards(rendered registrationfile.Hooks) registrationfile.Hooks {
	var guards registrationfile.Hooks
	for _, event := range rendered {
		for _, group := range event.Groups {
			if len(group.Handlers) > 0 && len(guardsOf(group)) == len(group.Handlers) {
				guards = guards.With(event.Name, append(slices.Clone(guards.Of(event.Name)), group))
			}
		}
	}
	return guards
}

func guardsOf(group registrationfile.Group) []string {
	var ids []string
	for _, handler := range group.Handlers {
		if found := guard().FindStringSubmatch(handler.Command); found != nil {
			ids = append(ids, found[1])
		}
	}
	return ids
}

// GuardsProblem says why the guards are not whole, or "" when they run each
// of the three once.
func GuardsProblem(guards registrationfile.Hooks) string {
	var ids []string
	for _, event := range guards {
		for _, group := range event.Groups {
			ids = append(ids, guardsOf(group)...)
		}
	}
	if slices.Equal(slices.Sorted(slices.Values(ids)), []string{"command-guard", "files-guard", "secrets-guard"}) {
		return ""
	}
	found := "none"
	if len(ids) > 0 {
		found = strings.Join(ids, ", ")
	}
	return "render: agent-hook's guards are " + found + ", not files-guard, secrets-guard, command-guard"
}

// WithOlderGuards adds the registered groups that run a guard with another
// declaration than the wanted ones. A session that started before this
// release trusts only those.
func WithOlderGuards(wanted, registered registrationfile.Hooks) registrationfile.Hooks {
	for _, event := range registered {
		groups := slices.Clone(wanted.Of(event.Name))
		for _, group := range event.Groups {
			if len(guardsOf(group)) > 0 && !slices.ContainsFunc(wanted.Of(event.Name), group.Equal) {
				groups = append(groups, group)
			}
		}
		wanted = wanted.With(event.Name, groups)
	}
	return wanted
}

// OwnedBy are the groups of one owner, by event, in their order.
func OwnedBy(home hookown.Home, hooks registrationfile.Hooks, owner hookown.Owner) registrationfile.Hooks {
	var owned registrationfile.Hooks
	for _, event := range hooks {
		groups := slices.DeleteFunc(slices.Clone(event.Groups), func(g registrationfile.Group) bool { return home.OwnerOf(g) != owner })
		if len(groups) > 0 {
			owned = append(owned, registrationfile.Event{Name: event.Name, Groups: groups})
		}
	}
	return owned
}

// Place gives a home these groups of the scripts and of agent-hook, and
// nothing else of its own. It fails when a group that must stay would move or
// change, which leaves the home as it is.
func Place(home hookown.Home, hooks, scripts, agentHook registrationfile.Hooks) (registrationfile.Hooks, error) {
	retired := retire(home, hooks)
	withScripts := reconcile(home, retired, hookown.Scripts, scripts)
	placed := reconcile(home, withScripts, hookown.AgentHook, agentHook)
	changed := map[hookown.Owner]bool{
		hookown.Scripts:   !OwnedBy(home, retired, hookown.Scripts).Equal(OwnedBy(home, withScripts, hookown.Scripts)),
		hookown.AgentHook: !OwnedBy(home, withScripts, hookown.AgentHook).Equal(OwnedBy(home, placed, hookown.AgentHook)),
	}
	return placed, check(home, hooks, placed, changed, scripts, agentHook)
}

func retire(home hookown.Home, hooks registrationfile.Hooks) registrationfile.Hooks {
	for _, event := range hooks {
		groups := slices.Clone(event.Groups)
		for i, group := range groups {
			if home.OwnerOf(group) == hookown.Retired {
				groups[i] = group.Emptied()
			}
		}
		hooks = hooks.With(event.Name, groups)
	}
	return hooks
}

// reconcile makes the owner's groups the desired ones. Whose a group is gets
// read again here, after the owner before has been placed.
func reconcile(home hookown.Home, hooks registrationfile.Hooks, owner hookown.Owner, desired registrationfile.Hooks) registrationfile.Hooks {
	result := hooks
	for _, event := range hooks {
		result = result.With(event.Name, reconcileEvent(home, event.Groups, owner, desired.Of(event.Name)))
	}
	for _, event := range desired {
		if len(event.Groups) > 0 && !slices.ContainsFunc(hooks, func(e registrationfile.Event) bool { return e.Name == event.Name }) {
			result = result.With(event.Name, reconcileEvent(home, nil, owner, event.Groups))
		}
	}
	return result
}

// reconcileEvent keeps an owner's group that is still wanted where it is,
// so Codex goes on trusting it, and empties the owner's others in place.
// Each wanted group that is left fills, with its matcher, one just emptied,
// else any empty one (another owner's, after an uninstall), else it goes
// past the end. Codex runs every handler that matches, so order is free.
func reconcileEvent(home hookown.Home, groups []registrationfile.Group, owner hookown.Owner, desired []registrationfile.Group) []registrationfile.Group {
	groups = slices.Clone(groups)
	var own []int
	for i, group := range groups {
		if home.OwnerOf(group) == owner {
			own = append(own, i)
		}
	}
	kept := map[int]bool{}
	var left []registrationfile.Group
	for _, wanted := range desired {
		at := slices.IndexFunc(own, func(i int) bool { return !kept[i] && groups[i].Equal(wanted) })
		if at < 0 {
			left = append(left, wanted)
			continue
		}
		kept[own[at]] = true
	}
	freed := slices.DeleteFunc(own, func(i int) bool { return kept[i] })
	for _, i := range freed {
		groups[i] = groups[i].Emptied()
	}
	for _, wanted := range left {
		fits := func(i int) bool { return len(groups[i].Handlers) == 0 && groups[i].Matcher == wanted.Matcher }
		slot := slices.IndexFunc(groups, func(g registrationfile.Group) bool { return len(g.Handlers) == 0 && g.Matcher == wanted.Matcher })
		if at := slices.IndexFunc(freed, fits); at >= 0 {
			slot = freed[at]
		}
		if slot < 0 {
			groups = append(groups, wanted)
			continue
		}
		groups[slot] = wanted
	}
	return groups
}

// check says why the new hooks do not keep what a placement must keep:
// every group's position, every group of the user, every group of an owner
// whose groups did not change, and every group that is still wanted.
func check(home hookown.Home, before, after registrationfile.Hooks, changed map[hookown.Owner]bool, wanted ...registrationfile.Hooks) error {
	for _, event := range before {
		groups := after.Of(event.Name)
		if len(groups) < len(event.Groups) {
			return fmt.Errorf("a group of %s was removed", event.Name)
		}
		for i, group := range event.Groups {
			if groups[i].Equal(group) || len(group.Handlers) == 0 {
				continue
			}
			switch owner := home.OwnerOf(group); owner {
			case hookown.Retired:
			case hookown.Scripts, hookown.AgentHook:
				if !changed[owner] {
					return fmt.Errorf("%s group %s[%d] changed, but no %s group had to", owner, event.Name, i, owner)
				}
			default:
				return fmt.Errorf("user group %s[%d] moved or changed", event.Name, i)
			}
		}
		for _, hooks := range wanted {
			for _, group := range hooks.Of(event.Name) {
				if stayed(event.Groups, groups, group) < min(count(event.Groups, group), count(hooks.Of(event.Name), group)) {
					return fmt.Errorf("a group of %s that is still wanted moved", event.Name)
				}
			}
		}
	}
	return nil
}

// stayed is how many of the groups equal to one are where they were.
func stayed(before, after []registrationfile.Group, wanted registrationfile.Group) int {
	n := 0
	for i, group := range before {
		if group.Equal(wanted) && after[i].Equal(wanted) {
			n++
		}
	}
	return n
}

func count(groups []registrationfile.Group, wanted registrationfile.Group) int {
	return stayed(groups, groups, wanted)
}
