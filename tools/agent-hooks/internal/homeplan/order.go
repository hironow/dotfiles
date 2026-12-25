package homeplan

import (
	"fmt"
	"strings"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/hookown"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registrationfile"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

// Order is what a run wants of one home and can give it: everything a plan
// needs but what is in the home now.
type Order struct {
	Operation Operation
	Key       string
	Home      hookown.Home
	// File is the path of the home's registration file.
	File string
	// Scripts is the scripts' registration, when HasScripts (WithScripts).
	Scripts    registrationfile.Hooks
	HasScripts bool
	// ShellReason says why Codex's shell cannot run agent-hook, empty when it can.
	ShellReason string
	// OlderGuards and Everything are what Codex's home gets beside this
	// release's guards (Facts).
	OlderGuards, Everything bool
	// Release and Rendered come from Offered. Without them, Reason says why.
	Release  switchjournal.Release
	Rendered registrationfile.Hooks
	Reason   string
}

// FileName is the name of a harness's registration file.
func FileName(harness hookown.Harness) string {
	if harness == hookown.Codex {
		return "hooks.json"
	}
	return "settings.json"
}

// WithScripts is the order with the scripts' registration, the value of its
// hooks. None, or null, is a home that has no scripts to go back to.
func (o Order) WithScripts(raw []byte) (Order, error) {
	if raw == nil || string(raw) == "null" {
		return o, nil
	}
	hooks, err := registrationfile.ParseHooks(raw)
	if err != nil {
		return o, fmt.Errorf("scripts: %w", err)
	}
	o.Scripts, o.HasScripts = hooks, true
	return o, nil
}

// AsksShell reports whether the plan needs to know if Codex's shell runs
// agent-hook.
func (o Order) AsksShell() bool {
	return o.Home.Harness == hookown.Codex && o.Operation != Uninstall
}

// Render is what to ask agent-hook render for this home's registration.
func (o Order) Render(at switchjournal.Place) []string {
	args := []string{"--harness", string(o.Home.Harness), "--os", at.OS, "--binary", at.Link(o.Key)}
	switch {
	case o.Home.Harness != hookown.Codex: // Claude starts the program itself
		return args
	case at.OS == "windows":
		return append(args, "--shell", "powershell")
	default:
		return append(args, "--shell", "sh")
	}
}

// Rendered is what agent-hook render answered.
type Rendered struct {
	Exit    int
	Text    []byte // the registration
	Problem string // what it wrote about a failure
}

// Offered is the order with a release and what it rendered for this home. A
// render that failed, or that cannot be the home's registration, leaves it
// without one.
func (o Order) Offered(release switchjournal.Release, rendered Rendered) Order {
	if rendered.Exit != 0 {
		return o.without(fmt.Sprintf("exit status %d: %s", rendered.Exit, strings.TrimSpace(rendered.Problem)))
	}
	file, err := registrationfile.Parse(rendered.Text)
	if err != nil {
		return o.without(err.Error())
	}
	if problem := RenderProblem(o.Home, file.Hooks()); problem != "" {
		return o.without(problem)
	}
	o.Release, o.Rendered = release, file.Hooks()
	return o
}

func (o Order) without(problem string) Order {
	o.Release, o.Rendered, o.Reason = switchjournal.Release{}, nil, "render: "+problem
	return o
}

// Decided is what an order does to its home, as the home was seen.
type Decided struct {
	Action Action
	Reason string
	// Changes says whether there is something to do or to tell: the plan
	// writes, or the home stops.
	Changes bool
	Switch  switchjournal.Switch

	key, release string
}

// Decide plans the home as it was seen, and how the plan is carried out.
func (o Order) Decide(seen switchjournal.Seen, at switchjournal.Place) Decided {
	if problem := seen.Unreadable(o.Key, at); problem != "" {
		return o.Unreadable(problem)
	}
	file, err := registrationfile.Parse(seen.File)
	if err != nil {
		return o.Unreadable(o.File + ": " + err.Error())
	}
	facts := Facts{
		Operation: o.Operation, Key: o.Key, Home: o.Home,
		File: file, Absent: seen.File == nil,
		Target: seen.Target, Marked: seen.Mark != switchjournal.Nothing,
		Release: o.Release.Path, Rendered: o.Rendered, Reason: o.Reason,
		Scripts: o.Scripts, HasScripts: o.HasScripts, ShellReason: o.ShellReason,
		OlderGuards: o.OlderGuards, Everything: o.Everything,
	}
	plan := Of(facts)
	return Decided{
		Action: plan.Action, Reason: plan.Reason,
		Changes: plan.Changes(facts) || plan.Action == Stop,
		Switch:  o.change(plan, seen, at),
		key:     o.Key, release: o.Release.ID,
	}
}

// Unreadable stops a home that could not be read, and it alone.
func (o Order) Unreadable(problem string) Decided {
	reason := "cannot read the home's state: " + problem
	return Decided{
		Action: Stop, Reason: reason, Changes: true, Switch: switchjournal.Refused(reason),
		key: o.Key, release: o.Release.ID,
	}
}

// change is how a plan is carried out. A register, an install and an
// unregister change parts that rely on each other, so they are one journaled
// switch. Every other plan changes one part at most.
func (o Order) change(plan Plan, seen switchjournal.Seen, at switchjournal.Place) switchjournal.Switch {
	if plan.Action == Stop {
		return switchjournal.Refused(plan.Reason)
	}
	journal := switchjournal.Journal{
		Home: o.Key,
		Link: &switchjournal.LinkChange{Path: at.Link(o.Key), Old: seen.Target, New: plan.Target},
		File: switchjournal.FileChange{Path: o.File, Old: seen.File, New: seen.File},
		Mark: switchjournal.MarkChange{Path: at.Mark(o.Key), Old: seen.Mark != switchjournal.Nothing, New: plan.Marked},
	}
	if plan.Writes {
		journal.File.New = plan.File.Bytes()
	}
	switch {
	case plan.Action == Link:
		return switchjournal.Alone(journal, switchjournal.Step{Do: switchjournal.SwitchLink, Target: plan.Target})
	case plan.Action == Unregister && journal.File.New == nil:
		// There is no registration, and none is written: the mark is all.
		return switchjournal.Alone(journal, switchjournal.Step{Do: switchjournal.SetMark, Marked: plan.Marked})
	case plan.Action == Unregister:
		journal.Kind, journal.Link = switchjournal.Unregister, nil
		return switchjournal.Begin(journal, at)
	case plan.Action == Register, plan.Action == Installed:
		journal.Kind, journal.Release = switchjournal.Kind(plan.Action), &o.Release
		return switchjournal.Begin(journal, at)
	case plan.Writes:
		return switchjournal.Alone(journal, switchjournal.Step{Do: switchjournal.WriteFile, File: journal.File.New})
	default:
		return switchjournal.Alone(journal, switchjournal.Step{Do: switchjournal.Finish})
	}
}

// Result is what a run tells of one home.
type Result struct {
	Key       string
	Action    Action
	Status    switchjournal.Status
	Reason    string
	ReleaseID string
}

// Result is the decision's result, given how its switch ended.
func (d Decided) Result(how switchjournal.Result) Result {
	result := Result{d.key, d.Action, how.Status, how.Reason, d.release}
	if how.Status == switchjournal.Committed {
		result.Reason = d.Reason
	}
	return result
}

// NotAsked is the result of a home that is not one of the run's.
func NotAsked(key string) Result {
	return Result{Key: key, Action: Stop, Status: switchjournal.Stopped, Reason: "this run was not asked about it"}
}

// Message is the line that a person reads.
func (r Result) Message() string {
	about := "agent-hook: " + r.Key + " "
	switch r.Status {
	case switchjournal.Restored:
		return about + "restored: " + r.Reason + "; its registration is as it was"
	case switchjournal.Abandoned:
		return about + "stopped: " + r.Reason + "; nothing of the change remains; run sync again"
	case switchjournal.Stopped:
		return about + "stopped: " + r.Reason
	}
	switch r.Action {
	case Register, Installed:
		return about + "wired (" + r.ReleaseID + ")"
	case Link:
		return about + "link moved to " + r.ReleaseID
	case Keep:
		return about + "kept: " + r.Reason
	case Scripts:
		return about + "scripts: " + r.Reason
	case Unregister, Uninstalled:
		return about + "uninstalled"
	default:
		return about + "unchanged"
	}
}
