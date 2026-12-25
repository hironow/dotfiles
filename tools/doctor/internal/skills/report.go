package skills

import (
	"fmt"
	"slices"
	"strings"
)

// Report collects what one run did in every home.
type Report struct {
	placed    map[Verb][]string
	kept      []string
	missing   []string
	recovered []string
	unlisted  []string
	untouched []string
	failed    []string
	noLinks   bool
}

// Message is one line for the person. A problem goes to stderr.
type Message struct {
	Text    string
	Problem bool
}

// Placed adds a skill that was put into a home.
func (r *Report) Placed(verb Verb, label string) {
	if r.placed == nil {
		r.placed = map[Verb][]string{}
	}
	r.placed[verb] = append(r.placed[verb], label)
}

// Kept adds a person's edit that was left alone.
func (r *Report) Kept(label string) { r.kept = append(r.kept, label) }

// Missing adds a declared skill the store does not hold.
func (r *Report) Missing(skill string) { r.missing = append(r.missing, skill) }

// Recovered adds a skill that an interrupted swap had taken away and that is
// back.
func (r *Report) Recovered(label string) { r.recovered = append(r.recovered, label) }

// Unlisted adds the names in a home that look like an unfinished swap but
// belong to no known one.
func (r *Report) Unlisted(folder string, names []string) {
	for _, name := range names {
		r.unlisted = append(r.unlisted, folder+"/skills/"+name)
	}
}

// Untouched adds a home where nothing was written, and why.
func (r *Report) Untouched(folder, why string) {
	r.untouched = append(r.untouched, folder+": "+why)
}

// Failed adds a placement that did not succeed.
func (r *Report) Failed(label string, err error) {
	r.failed = append(r.failed, fmt.Sprintf("%s (%v)", label, err))
}

// NoLinks says that a home took no symbolic link.
func (r *Report) NoLinks() { r.noLinks = true }

// ExitCode is 1 when a person has something to do.
func (r *Report) ExitCode() int {
	return min(len(r.kept)+len(r.missing)+len(r.untouched)+len(r.failed), 1)
}

// Messages are the lines of the report: every skill, then the counts.
func (r *Report) Messages() []Message {
	var out []Message
	say := func(problem bool, format string, lines []string) {
		for _, line := range lines {
			out = append(out, Message{Text: fmt.Sprintf(format, line), Problem: problem})
		}
	}
	verbs := []Verb{Linked, Copied, Refreshed, Replaced}
	say(false, "↩️  recovered after an interrupted run: %s", r.recovered)
	for _, verb := range verbs {
		say(false, fmt.Sprintf("   %-9s %%s", verb), r.placed[verb])
	}
	say(false, "⚠️  kept (differs from the store; --force replaces): %s", r.kept)
	say(false, "⚠️  leftover of an unknown swap (not touched; look at it, then remove it yourself): %s", r.unlisted)
	say(true, "❌ not in the store (run restore): %s", r.missing)
	say(true, "❌ home not touched: %s", r.untouched)
	say(true, "❌ not placed: %s", r.failed)
	if r.noLinks {
		say(false, "%s", []string{"⚠️  symlinks unavailable here; consumers hold tracked copies instead"})
	}
	var counts []string
	for _, verb := range verbs {
		counts = append(counts, fmt.Sprintf("%s %d", verb, len(r.placed[verb])))
	}
	counts = slices.Concat(counts, []string{
		fmt.Sprintf("kept %d", len(r.kept)), fmt.Sprintf("missing %d", len(r.missing)),
		fmt.Sprintf("recovered %d", len(r.recovered)), fmt.Sprintf("failed %d", len(r.failed)+len(r.untouched)),
	})
	return append(out, Message{Text: "   " + strings.Join(counts, ", ")})
}
