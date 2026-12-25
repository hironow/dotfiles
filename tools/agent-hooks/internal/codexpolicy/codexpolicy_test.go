package codexpolicy

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/hookown"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
)

var home = hookown.Home{Harness: hookown.Codex, Directory: "/h/.codex"}

// group reads one group of a test layout, written as <what>@<matcher>:
// s1 is a script, u1 a command of the user's, r rtk's own hook, e an empty
// group, and any other word the agent-hook hooks it names (joined by +).
func group(t testing.TB, text string) registrationfile.Group {
	t.Helper()
	what, matcher, _ := strings.Cut(text, "@")
	var handlers []string
	add := func(command string) {
		handlers = append(handlers, fmt.Sprintf(`{"type":"command","command":%q}`, command))
	}
	switch {
	case what == "e":
	case what == "r":
		add("rtk hook codex")
	case what[0] == 's' && len(what) == 2:
		add("bash /h/.codex/hooks/" + what + ".sh")
	case what[0] == 'u' && len(what) == 2:
		add("mine " + what)
	default:
		for hook := range strings.SplitSeq(what, "+") {
			add("'/d/dotfiles/agent-hooks/current/codex/agent-hook' codex pre --hook " + hook)
		}
	}
	member := ""
	if matcher != "" {
		member = fmt.Sprintf(`"matcher":%q,`, matcher)
	}
	file, err := registrationfile.Parse(fmt.Appendf(nil, `{"hooks":{"Pre":[{%s"hooks":[%s]}]}}`, member, strings.Join(handlers, ",")))
	if err != nil {
		t.Fatal(err)
	}
	return file.Hooks().Of("Pre")[0]
}

// layout reads events written as "Pre: s1@Bash u1; Post: e".
func layout(t testing.TB, text string) registrationfile.Hooks {
	t.Helper()
	var hooks registrationfile.Hooks
	for event := range strings.SplitSeq(text, ";") {
		name, groups, found := strings.Cut(event, ":")
		if !found {
			continue
		}
		var parsed []registrationfile.Group
		for text := range strings.FieldsSeq(groups) {
			parsed = append(parsed, group(t, text))
		}
		hooks = append(hooks, registrationfile.Event{Name: strings.TrimSpace(name), Groups: parsed})
	}
	return hooks
}

func show(hooks registrationfile.Hooks) string {
	var file registrationfile.File
	return string(file.WithHooks(hooks).Bytes())
}

const (
	files   = "files-guard+secrets-guard@Edit"
	command = "command-guard@Bash"
)

func TestGuardsAreTheGroupsThatRunOnlyGuards(t *testing.T) {
	for name, c := range map[string]struct{ rendered, want string }{
		"beside others":         {"Pre: " + files + " " + command + " rtk@Bash; Post: formatter@Edit", "Pre: " + files + " " + command},
		"a guard with another":  {"Pre: command-guard+rtk@Bash rtk+command-guard@Bash", ""},
		"in two events":         {"Pre: " + files + "; Post: formatter " + command, "Pre: " + files + "; Post: " + command},
		"an empty group":        {"Pre: e@Bash", ""},
		"a name that is longer": {"Pre: command-guard-2@Bash", ""},
		"nothing":               {"", ""},
	} {
		if got, want := Guards(layout(t, c.rendered)), layout(t, c.want); !got.Equal(want) {
			t.Errorf("%s: %s, want %s", name, show(got), show(want))
		}
	}
}

func TestTheGuardsAreWholeWhenEachRunsOnce(t *testing.T) {
	for guards, want := range map[string]string{
		"Pre: " + files + " " + command:                        "",
		"Pre: " + command + "; Post: " + files:                 "",
		"Pre: " + command:                                      "command-guard",
		"Pre: " + files + " " + command + " " + command:        "files-guard, secrets-guard, command-guard, command-guard",
		"Pre: files-guard+files-guard@Edit command-guard@Bash": "files-guard, files-guard, command-guard",
		"": "none",
	} {
		if want != "" {
			want = "render: agent-hook's guards are " + want + ", not files-guard, secrets-guard, command-guard"
		}
		if got := GuardsProblem(layout(t, guards)); got != want {
			t.Errorf("%s: %q, want %q", guards, got, want)
		}
	}
}

func TestOlderGuardsAreTheRegisteredOnesWithAnotherDeclaration(t *testing.T) {
	const older = "command-guard+command-guard@Bash"
	for name, c := range map[string]struct{ wanted, registered, want string }{
		"one beside its new form":     {"Pre: " + command, "Pre: " + files + " " + older, "Pre: " + command + " " + files + " " + older},
		"none for the same one":       {"Pre: " + files + " " + command, "Pre: " + command + " " + command, "Pre: " + files + " " + command},
		"one that shares its group":   {"Pre: " + command, "Pre: command-guard+rtk@Bash", "Pre: " + command + " command-guard+rtk@Bash"},
		"no rtk and no formatter":     {"Pre: rtk@Bash", "Pre: rtk+rtk@Bash; Post: formatter@Edit", "Pre: rtk@Bash; Post: "},
		"one in an event of its own":  {"Pre: " + command, "Stop: " + command, "Pre: " + command + "; Stop: " + command},
		"nothing where there is none": {"Pre: " + command, "", "Pre: " + command},
	} {
		wanted := layout(t, c.wanted)
		if got, want := WithOlderGuards(wanted, layout(t, c.registered)), layout(t, c.want); !got.Equal(want) {
			t.Errorf("%s: %s, want %s", name, show(got), show(want))
		}
		if !wanted.Equal(layout(t, c.wanted)) {
			t.Errorf("%s: the groups it was given changed", name)
		}
	}
}

func TestOwnedByLeavesOutAnEventWithNoneOfThem(t *testing.T) {
	hooks := layout(t, "Pre: u1 s1@Bash "+command+" s2@Bash; Post: u1; Stop: "+command)
	for owner, want := range map[hookown.Owner]string{
		hookown.Scripts:   "Pre: s1@Bash s2@Bash",
		hookown.AgentHook: "Pre: " + command + "; Stop: " + command,
		hookown.Retired:   "",
	} {
		if got := OwnedBy(home, hooks, owner); !got.Equal(layout(t, want)) {
			t.Errorf("%s: %s", owner, show(got))
		}
	}
}

func TestPlace(t *testing.T) {
	const scripts = "Pre: s1@Edit s2@Bash; Post: s3@Edit"
	const guards = "Pre: " + files + " " + command
	for _, c := range []struct{ name, before, scripts, guards, want string }{
		{"a new home", "", scripts, guards, "Pre: s1@Edit s2@Bash " + files + " " + command + "; Post: s3@Edit"},
		{"nothing changes", "Pre: u1 " + command + " s2@Bash u2 " + files + " s1@Edit; Post: s3@Edit", scripts, guards, "Pre: u1 " + command + " s2@Bash u2 " + files + " s1@Edit; Post: s3@Edit"},
		{"no longer wanted", "Pre: " + files + " u1 " + command, "", "", "Pre: e@Edit u1 e@Bash"},
		{"an event no one wants", "Stop: s1@Edit u1", "", guards, "Stop: e@Edit u1; Pre: " + files + " " + command},
		{"an event with no groups", "Stop: ", "Post: ", "", "Stop: "},
		{"its own place first", "Pre: e@Bash s1@Bash", "Pre: s2@Bash", "", "Pre: e@Bash s2@Bash"},
		{"then any empty one", "Pre: u1 e@Bash s1@Edit", "Pre: s2@Bash s1@Edit", "", "Pre: u1 s2@Bash s1@Edit"},
		{"only with its matcher", "Pre: e@Edit e s1@Edit", "Pre: s2@Bash", "", "Pre: e@Edit e e@Edit s2@Bash"},
		{"no matcher is a matcher", "Pre: e@Bash e", "Pre: s2", "", "Pre: e@Bash s2"},
		{"one empty group for each", "Pre: e@Bash u1 e@Bash", "Pre: s1@Bash s2@Bash s3@Bash", "", "Pre: s1@Bash u1 s2@Bash s3@Bash"},
		{"the guards into an emptied script", "Pre: s1@Bash", "", "Pre: " + command, "Pre: " + command},
		{"rtk's own hook goes", "Pre: r@Bash u1", "", "Pre: " + command, "Pre: " + command + " u1"},
		{"rtk's own hook makes room for a script", "Pre: r@Bash s1@Edit", "Pre: s2@Bash s1@Edit", "", "Pre: s2@Bash s1@Edit"},
		{"a group too many", "Pre: s1@Bash s1@Bash", "Pre: s1@Bash", "", "Pre: s1@Bash e@Bash"},
		{"a group wanted twice", "Pre: s1@Bash", "Pre: s1@Bash s1@Bash", "", "Pre: s1@Bash s1@Bash"},
		{"another matcher", "Pre: s1@Bash u1", "Pre: s1@Edit", "", "Pre: e@Bash u1 s1@Edit"},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := layout(t, c.before)
			got, err := Place(home, before, layout(t, c.scripts), layout(t, c.guards))
			if want := layout(t, c.want); err != nil || !got.Equal(want) {
				t.Errorf("%v\n%s\nwant\n%s", err, show(got), show(want))
			}
			if !before.Equal(layout(t, c.before)) {
				t.Error("the hooks it was given changed")
			}
		})
	}
}

// Codex trusts a group by its place and its text, so over any run of changes
// every group of the user, and every group that is still wanted, stays put.
func TestPlaceKeepsWhatMustStayOverRandomLayouts(t *testing.T) {
	pool := []string{"u1", "u2@Bash", "s1@Bash", "s2@Bash", "s3@Edit", command, files, "rtk@Bash", "r@Bash", "e@Bash", "e@Edit", "e", "s1+rtk@Bash"}
	events := []string{"Pre", "Post", "Stop"}
	for seed := range uint64(400) {
		rng := rand.New(rand.NewPCG(seed, 0))
		random := func(keep func(string) bool) registrationfile.Hooks {
			var hooks registrationfile.Hooks
			for _, event := range events[:rng.IntN(len(events)+1)] {
				groups := []registrationfile.Group{}
				for range rng.IntN(6) {
					if text := pool[rng.IntN(len(pool))]; keep(text) {
						groups = append(groups, group(t, text))
					}
				}
				hooks = append(hooks, registrationfile.Event{Name: event, Groups: groups})
			}
			return hooks
		}
		hooks := random(func(string) bool { return true })
		for range 5 {
			scripts := random(func(text string) bool { return text[0] == 's' && len(strings.Split(text, "@")[0]) == 2 })
			guards := random(func(text string) bool { return text == command || text == files })
			placed, err := Place(home, hooks, scripts, guards)
			if err != nil {
				t.Fatalf("seed %d: %v\n%s", seed, err, show(hooks))
			}
			assertPlaced(t, seed, hooks, placed, scripts, guards)
			hooks = placed
		}
	}
}

func assertPlaced(t *testing.T, seed uint64, before, after, scripts, guards registrationfile.Hooks) {
	t.Helper()
	for owner, wanted := range map[hookown.Owner]registrationfile.Hooks{hookown.Scripts: scripts, hookown.AgentHook: guards, hookown.Retired: nil} {
		for _, event := range after {
			got, want := OwnedBy(home, after, owner).Of(event.Name), wanted.Of(event.Name)
			if len(got) != len(want) || slices.ContainsFunc(want, func(g registrationfile.Group) bool { return count(got, g) != count(want, g) }) {
				t.Fatalf("seed %d: %s's groups of %s are not the wanted ones:\n%s", seed, owner, event.Name, show(after))
			}
		}
		for _, event := range before {
			for _, g := range wanted.Of(event.Name) {
				stays := min(count(event.Groups, g), count(wanted.Of(event.Name), g))
				same := 0
				for i, old := range event.Groups {
					if old.Equal(g) && after.Of(event.Name)[i].Equal(g) {
						same++
					}
				}
				if same < stays {
					t.Fatalf("seed %d: a wanted group of %s moved:\n%s\n%s", seed, event.Name, show(before), show(after))
				}
			}
		}
	}
	for _, event := range before {
		for i, g := range event.Groups {
			if owner := home.OwnerOf(g); (owner == hookown.Person && len(g.Handlers) > 0 || owner == hookown.Mixed) && !after.Of(event.Name)[i].Equal(g) {
				t.Fatalf("seed %d: the user's group %s[%d] changed:\n%s\n%s", seed, event.Name, i, show(before), show(after))
			}
		}
	}
}

// Codex trusts a guard where it stands, so the write that takes the scripts
// away and registers rtk may not move one, though the groups of both change.
func TestCheckRefusesToMoveWhatIsStillWanted(t *testing.T) {
	both := map[hookown.Owner]bool{hookown.Scripts: true, hookown.AgentHook: true}
	const moved = "a group of Pre that is still wanted moved"
	for _, c := range []struct{ name, before, after, wanted, want string }{
		{"in its place", "Pre: s1@Bash " + command, "Pre: rtk@Bash " + command, "Pre: rtk@Bash " + command, ""},
		{"moved", "Pre: s1@Bash " + command, "Pre: " + command + " rtk@Bash", "Pre: rtk@Bash " + command, moved},
		{"gone", "Pre: s1@Bash " + command, "Pre: e@Bash rtk@Bash", "Pre: rtk@Bash " + command, moved},
		{"new", "Pre: s1@Bash", "Pre: e@Bash " + command, "Pre: " + command, ""},
		{"no longer wanted", "Pre: s1@Bash " + command, "Pre: e@Bash e@Bash", "", ""},
		{"registered twice, wanted once", "Pre: " + command + " " + command, "Pre: e@Bash " + command, "Pre: " + command, ""},
		{"registered twice, one of two moved", "Pre: " + command + " " + command, "Pre: " + command + " e@Bash " + command, "Pre: " + command + " " + command, moved},
		{"registered once, wanted twice", "Pre: " + command, "Pre: " + command + " " + command, "Pre: " + command + " " + command, ""},
	} {
		// The groups of the scripts come first, and agent-hook's after them.
		wanted := layout(t, c.wanted)
		for owner, asked := range map[hookown.Owner][]registrationfile.Hooks{hookown.Scripts: {wanted, nil}, hookown.AgentHook: {nil, wanted}} {
			got := ""
			if err := check(home, layout(t, c.before), layout(t, c.after), both, asked...); err != nil {
				got = err.Error()
			}
			if got != c.want {
				t.Errorf("%s, of %s: %q, want %q", c.name, owner, got, c.want)
			}
		}
	}
}

// Place never makes these, so the rule that would stop it is tested itself.
func TestCheckRefusesWhatMayNotChange(t *testing.T) {
	const mixed = "Pre: s1@Bash u1 " + command + " r@Bash e@Bash; Post: u2"
	for _, c := range []struct {
		name, after string
		changed     hookown.Owner
		want        string
	}{
		{"the same", mixed, "", ""},
		{"more groups", "Pre: s1@Bash u1 " + command + " r@Bash e@Bash u2; Post: u2; Stop: u1", "", ""},
		{"an empty group filled", "Pre: s1@Bash u1 " + command + " r@Bash s2@Bash; Post: u2", "", ""},
		{"rtk's own hook gone", "Pre: s1@Bash u1 " + command + " e@Bash e@Bash; Post: u2", "", ""},
		{"a group short", "Pre: s1@Bash u1 " + command + " r@Bash; Post: u2", "", "a group of Pre was removed"},
		{"an event short", "Pre: s1@Bash u1 " + command + " r@Bash e@Bash", "", "a group of Post was removed"},
		{"a user's group", "Pre: s1@Bash u2 " + command + " r@Bash e@Bash; Post: u2", hookown.Scripts, "user group Pre[1] moved or changed"},
		{"a script", "Pre: s2@Bash u1 " + command + " r@Bash e@Bash; Post: u2", hookown.AgentHook, "scripts group Pre[0] changed, but no scripts group had to"},
		{"a script that had to", "Pre: s2@Bash u1 " + command + " r@Bash e@Bash; Post: u2", hookown.Scripts, ""},
		{"a guard", "Pre: s1@Bash u1 e@Bash r@Bash e@Bash; Post: u2", hookown.Scripts, "agent-hook group Pre[2] changed, but no agent-hook group had to"},
		{"a guard that had to", "Pre: s1@Bash u1 e@Bash r@Bash e@Bash; Post: u2", hookown.AgentHook, ""},
	} {
		got := ""
		if err := check(home, layout(t, mixed), layout(t, c.after), map[hookown.Owner]bool{c.changed: true}); err != nil {
			got = err.Error()
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
