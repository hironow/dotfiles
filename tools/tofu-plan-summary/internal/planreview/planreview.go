// Package planreview decides what a reviewer sees of an OpenTofu plan, and
// whether the plan is the one that was reviewed. It knows config addresses and
// actions only. The .tf files already publish an address; an attribute value
// may identify a private project, so no value enters this package.
package planreview

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// Change is what the plan does to one resource.
type Change struct {
	Address string
	Type    string
	Name    string
	Actions []string
}

// Requirements is what the plan must hold. The zero value asks for nothing.
type Requirements struct {
	// CreatesOnly refuses to touch what exists: on a shared project that is
	// most likely a name collision with another stack.
	CreatesOnly bool
	// Prefixes, when there are any, start the name of every changed resource.
	Prefixes []string
	// Reviewed, when present, is exactly what the plan changes.
	Reviewed *ReviewedList
}

// ReviewedList is a file of `<marker> <address>` lines, with # comments.
type ReviewedList struct {
	Source string
	Text   string
	// Unreadable is why there is no text. It is a violation like any other, so
	// that the operator still sees the summary the list is written from.
	Unreadable string
}

// step is a change as the summary prints it and a reviewed list names it.
type step struct{ marker, address string }

func (s step) String() string { return s.marker + " " + s.address }

// markers is every marker a reviewed list may use, in the order of the help.
const markers = "+ +/- - -/+ . < ~"

func marker(actions []string) string {
	joined := strings.Join(actions, "/")
	switch joined {
	case "create":
		return "+"
	case "delete":
		return "-"
	case "update":
		return "~"
	case "delete/create":
		return "-/+"
	case "create/delete":
		return "+/-"
	case "read":
		return "<"
	case "forget":
		return "."
	}
	return joined
}

func steps(changes []Change) []step {
	var out []step
	for _, c := range changes {
		out = append(out, step{marker(c.Actions), c.Address})
	}
	return out
}

// List is the changes that do something, in the order of their addresses. It
// refuses a change it could not show, because a reviewer would miss it. The
// error gives the position only: whatever is there may be a value.
func List(planned []Change) ([]Change, error) {
	var out []Change
	for i, c := range planned {
		missing := ""
		switch {
		case c.Address == "":
			missing = "address"
		case c.Type == "":
			missing = "type"
		case c.Name == "":
			missing = "name"
		case len(c.Actions) == 0:
			missing = "actions"
		}
		if missing != "" {
			return nil, fmt.Errorf("resource change %d has no %s", i+1, missing)
		}
		if !slices.Equal(c.Actions, []string{"no-op"}) {
			out = append(out, c)
		}
	}
	// A deposed object shares its address with the one that replaced it.
	slices.SortFunc(out, func(a, b Change) int {
		return cmp.Or(cmp.Compare(a.Address, b.Address), slices.Compare(a.Actions, b.Actions))
	})
	return out, nil
}

// Summary shows listed changes by action and address.
func Summary(changes []Change) string {
	var lines, types, marks []string
	for i, s := range steps(changes) {
		lines = append(lines, fmt.Sprintf("  %3s  %s\n", s.marker, s.address))
		types = append(types, changes[i].Type)
		marks = append(marks, s.marker)
	}
	var byMarker, byType []string
	for _, t := range tallies(marks) {
		byMarker = append(byMarker, fmt.Sprintf("%d '%s'", t.count, t.value))
	}
	for _, t := range tallies(types) {
		byType = append(byType, fmt.Sprintf("  %3d  %s\n", t.count, t.value))
	}
	return fmt.Sprintf("plan summary: %d resource change(s) [%s]\n", len(changes), strings.Join(byMarker, ", ")) +
		"(addresses only -- no attribute values are printed, deliberately)\n\n" +
		strings.Join(lines, "") +
		"\nby resource type:\n" +
		strings.Join(byType, "")
}

type tally struct {
	value string
	count int
}

// tallies counts the equal values, in the order of the values.
func tallies(values []string) []tally {
	var out []tally
	for _, value := range slices.Sorted(slices.Values(values)) {
		if last := len(out) - 1; last >= 0 && out[last].value == value {
			out[last].count++
			continue
		}
		out = append(out, tally{value, 1})
	}
	return out
}

// Violations is every requirement that the listed changes break.
func (r Requirements) Violations(changes []Change) []string {
	var out []string
	if r.CreatesOnly {
		out = appendFinding(out, "plan is not create-only; on a shared project an update or delete means this stack is touching a resource that already exists", touching(changes))
	}
	if len(r.Prefixes) > 0 {
		out = appendFinding(out, fmt.Sprintf("resource name(s) outside the expected prefixes %q", r.Prefixes), foreign(changes, r.Prefixes))
	}
	if r.Reviewed == nil {
		return out
	}
	reviewed, err := r.Reviewed.steps()
	if err != nil {
		return append(out, err.Error())
	}
	planned := steps(changes)
	out = appendFinding(out, fmt.Sprintf("change(s) the plan makes that %s does not list", r.Reviewed.Source), without(planned, reviewed))
	return appendFinding(out, fmt.Sprintf("change(s) %s lists that the plan does NOT make -- something that was reviewed is not going to happen", r.Reviewed.Source), without(reviewed, planned))
}

func appendFinding(out []string, finding string, items []string) []string {
	if len(items) == 0 {
		return out
	}
	return append(out, finding+":\n    "+strings.Join(items, "\n    "))
}

// touching is the changes to something that exists. A forget leaves the thing
// as it is, but gives up managing it.
func touching(changes []Change) []string {
	var out []string
	for i, s := range steps(changes) {
		if slices.ContainsFunc(changes[i].Actions, func(action string) bool {
			return slices.Contains([]string{"delete", "update", "forget"}, action)
		}) {
			out = append(out, s.String())
		}
	}
	return out
}

func foreign(changes []Change, prefixes []string) []string {
	var out []string
	for _, c := range changes {
		if !slices.ContainsFunc(prefixes, func(prefix string) bool { return strings.HasPrefix(c.Name, prefix) }) {
			out = append(out, c.Address)
		}
	}
	return out
}

// without is the steps that are not among the others, each once.
func without(all, others []step) []string {
	var left []step
	for _, s := range all {
		if !slices.Contains(others, s) {
			left = append(left, s)
		}
	}
	slices.SortFunc(left, func(a, b step) int {
		return cmp.Or(cmp.Compare(a.address, b.address), cmp.Compare(a.marker, b.marker))
	})
	var out []string
	for _, s := range slices.Compact(left) {
		out = append(out, s.String())
	}
	return out
}

// steps reads the list strictly: a mistyped line that got through would look
// like a change the plan misses, and send the reader to the wrong file.
func (l ReviewedList) steps() ([]step, error) {
	if l.Unreadable != "" {
		return nil, fmt.Errorf("--expect-changes: %s", l.Unreadable)
	}
	var out []step
	number := 0
	for line := range strings.Lines(l.Text) {
		number++
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) != 2 {
			return nil, fmt.Errorf("%s line %d: expected '<action> <address>', got %q. Actions are %s; one change per line, '#' starts a comment", l.Source, number, line, markers)
		}
		if !slices.Contains(strings.Fields(markers), fields[0]) {
			return nil, fmt.Errorf("%s line %d: %q is not an action. Use one of %s, exactly as the summary prints it", l.Source, number, fields[0], markers)
		}
		out = append(out, step{fields[0], fields[1]})
	}
	return out, nil
}
