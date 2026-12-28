// Package jobaudit measures where the time of a CI job goes: waiting for a
// runner, setup, running the job's recipe, and what comes after.
//
// The definitions are the ones in docs/agents/ci-speed.md:
//
//   - waiting is the job's started time minus its created time. A job with
//     `needs` is created when its needs finish, so their run time is not
//     counted as waiting;
//   - setup is the steps before the recipe step;
//   - running is the recipe step: the longest step that is the job's own work,
//     which excludes the steps GitHub adds ("Set up job", "Post ...",
//     "Complete job") and the steps that run a published action
//     ("Run owner/repo@<sha>"). A run of the audit data showed why: setup-uv took
//     3 s and the recipe 1 s, so "the longest step" named the wrong one;
//   - after is the steps behind it (cleanup, upload, post steps).
//
// The package is a pure core over values; the GitHub REST calls live elsewhere.
package jobaudit

import (
	"cmp"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Step is one step of a job.
type Step struct {
	Name      string
	Started   time.Time
	Completed time.Time
}

// Job is one job of one run attempt.
type Job struct {
	Name          string
	Workflow      string // the workflow file, such as "unit-test.yaml"
	RunID         int64
	Attempt       int
	Conclusion    string
	HeadSHA       string // the commit the run tested
	Event         string // what started the run: push, pull_request, ...
	RunCreated    time.Time
	RunConclusion string // how the run ended: success, failure, cancelled, ...
	Created       time.Time
	Started       time.Time
	Completed     time.Time
	Steps         []Step
}

// Options tune the summary.
type Options struct {
	// RecipeSteps names a job's recipe steps, by job name. Running is the span
	// from the first named step to the last. Without a name, running is the
	// job's longest own step (a guess that a long bootstrap can fool). A name
	// covers the job in every workflow, so the caller need not know which
	// workflow calls it; Row.Missing shows where the job has no such step.
	RecipeSteps map[string][]string
}

// Parts is how long each phase of one job took, in seconds.
type Parts struct {
	Waiting float64
	Setup   float64
	Running float64
	After   float64
	// Wall is the job's completed time minus its started time: what a runner is
	// paid for. It is more than Setup+Running+After, because GitHub reports no
	// step for the moments between steps.
	Wall float64
}

// Total is the seconds from the job's start to its end.
func (p Parts) Total() float64 { return p.Wall }

// Split cuts one job into its phases, with the longest step as its recipe.
func Split(j Job) Parts {
	p, _, _ := split(j, nil)
	return p
}

// split cuts one job into its phases. Running is the span from the first step
// named in recipe to the last, or the longest of the job's own steps when
// recipe is empty. It returns the label of what it counted as running ("" when
// nothing), and whether a named step was missing from the job.
func split(j Job, recipe []string) (Parts, string, bool) {
	p := Parts{Waiting: seconds(j.Created, j.Started), Wall: seconds(j.Started, j.Completed)}
	first, last := -1, -1
	missing := false
	if len(recipe) == 0 {
		first = recipeStep(j.Steps)
		last = first
	} else {
		for _, name := range recipe {
			i := slices.IndexFunc(j.Steps, func(s Step) bool { return s.Name == name })
			if i < 0 {
				missing = true
				continue
			}
			if first < 0 || i < first {
				first = i
			}
			last = max(last, i)
		}
	}
	if first < 0 {
		// Nothing in the job is its own work: the whole body is setup.
		for _, s := range j.Steps {
			p.Setup += seconds(s.Started, s.Completed)
		}
		return p, "", missing
	}
	for i, s := range j.Steps {
		d := seconds(s.Started, s.Completed)
		switch {
		case i < first:
			p.Setup += d
		case i <= last:
			p.Running += d
		default:
			p.After += d
		}
	}
	label := j.Steps[first].Name
	if last != first {
		label += " .. " + j.Steps[last].Name
	}
	return p, label, missing
}

// recipeStep returns the index of the job's own work: the longest step that is
// neither added by GitHub nor a published action. Ties keep the first step in job
// order. It returns -1 when there is no candidate.
func recipeStep(steps []Step) int {
	best, bestLen := -1, time.Duration(-1)
	for i, s := range steps {
		if s.Started.IsZero() || s.Completed.IsZero() || isPlatformStep(s.Name) {
			continue
		}
		if d := s.Completed.Sub(s.Started); d > bestLen {
			best, bestLen = i, d
		}
	}
	return best
}

const publishedAction = `^Run [\w.-]+/[\w./-]+@\S+`

// isPlatformStep reports whether GitHub added the step or it runs a published action.
func isPlatformStep(name string) bool {
	switch {
	case name == "Set up job", name == "Complete job":
		return true
	case strings.HasPrefix(name, "Post "):
		return true
	}
	return regexp.MustCompile(publishedAction).MatchString(name)
}

func seconds(from, to time.Time) float64 {
	if from.IsZero() || to.IsZero() || to.Before(from) {
		return 0
	}
	return to.Sub(from).Seconds()
}

// Percentile is the nearest-rank percentile (p in 1..100) of values.
func Percentile(values []float64, p float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	rank := int(float64(len(sorted))*p/100 + 0.999999999)
	rank = max(rank, 1)
	rank = min(rank, len(sorted))
	return sorted[rank-1]
}

// Row is the summary of one job of one workflow over many runs.
type Row struct {
	Job      string
	Workflow string // the workflow file, such as "unit-test.yaml"
	Samples  int
	Waiting  [2]float64 // p50, p95
	Setup    [2]float64
	Running  [2]float64
	After    [2]float64
	Total    [2]float64
	// RunnerSeconds is the sum of Total over all samples.
	RunnerSeconds float64
	// RecipeStep is the step counted as running, in most samples, and Agree
	// is how many samples counted that step. The report prints both, so a
	// guess that is wrong in some samples is visible.
	RecipeStep string
	Agree      int
	// Missing counts samples that lacked a named recipe step.
	Missing int
}

// finished reports whether a job measured something: it succeeded, failed, or
// ran into its timeout (the slow tail). A skipped or cancelled job did not.
func finished(conclusion string) bool {
	switch conclusion {
	case "success", "failure", "timed_out":
		return true
	}
	return false
}

// Summarize groups jobs by workflow and name and reports p50 and p95 per phase:
// two workflows can each have a "build" that does other work. Only jobs that
// finished count (see finished). Each run attempt is its own sample.
func Summarize(jobs []Job, opt Options) []Row {
	type key struct{ workflow, name string }
	groups := map[key][]Parts{}
	steps := map[key]map[string]int{}
	missed := map[key]int{}
	var order []key
	for _, j := range jobs {
		if !finished(j.Conclusion) {
			continue
		}
		k := key{j.Workflow, j.Name}
		if _, ok := groups[k]; !ok {
			order = append(order, k)
			steps[k] = map[string]int{}
		}
		p, step, missing := split(j, opt.RecipeSteps[j.Name])
		groups[k] = append(groups[k], p)
		steps[k][step]++
		if missing {
			missed[k]++
		}
	}
	rows := make([]Row, 0, len(order))
	for _, k := range order {
		parts := groups[k]
		step := mostCommon(steps[k])
		row := Row{Job: k.name, Workflow: k.workflow, Samples: len(parts), RecipeStep: step, Agree: steps[k][step], Missing: missed[k]}
		pick := func(f func(Parts) float64) [2]float64 {
			values := make([]float64, len(parts))
			for i, p := range parts {
				values[i] = f(p)
			}
			return [2]float64{Percentile(values, 50), Percentile(values, 95)}
		}
		row.Waiting = pick(func(p Parts) float64 { return p.Waiting })
		row.Setup = pick(func(p Parts) float64 { return p.Setup })
		row.Running = pick(func(p Parts) float64 { return p.Running })
		row.After = pick(func(p Parts) float64 { return p.After })
		row.Total = pick(Parts.Total)
		for _, p := range parts {
			row.RunnerSeconds += p.Total()
		}
		rows = append(rows, row)
	}
	slices.SortStableFunc(rows, func(a, b Row) int {
		switch {
		case a.Total[1] > b.Total[1]:
			return -1
		case a.Total[1] < b.Total[1]:
			return 1
		}
		return cmp.Or(strings.Compare(a.Job, b.Job), strings.Compare(a.Workflow, b.Workflow))
	})
	return rows
}

// mostCommon returns the key with the highest count, the smallest on a tie.
func mostCommon(counts map[string]int) string {
	best, bestCount := "", -1
	for _, k := range slices.Sorted(maps.Keys(counts)) {
		if counts[k] > bestCount {
			best, bestCount = k, counts[k]
		}
	}
	return best
}

// Render prints the rows as text, slowest p95 first.
func Render(rows []Row) string {
	var b []byte
	for _, r := range rows {
		b = fmt.Appendf(b, "%s  [%s]\n  n=%d  waiting %s  setup %s  running %s  after %s  total %s  runner seconds %.0f  running = %q (%d of %d)",
			r.Job, r.Workflow, r.Samples, pair(r.Waiting), pair(r.Setup), pair(r.Running), pair(r.After), pair(r.Total), r.RunnerSeconds, r.RecipeStep, r.Agree, r.Samples)
		if r.Missing > 0 {
			b = fmt.Appendf(b, "  named step missing in %d of %d", r.Missing, r.Samples)
		}
		b = append(b, '\n')
	}
	return string(b)
}

// Commit is one commit tested for one event: what a push is keyed by.
type Commit struct {
	HeadSHA string
	Event   string
}

// Push is every run one commit started for one event.
type Push struct {
	HeadSHA string
	Event   string
	// Result is the seconds from the first run's creation to the end of the
	// last job of the first attempts: when the pull request had its result.
	Result float64
	// RunnerSeconds is the wall time of every job of every attempt.
	RunnerSeconds float64
}

// PushSummary is Pushes' result.
type PushSummary struct {
	Pushes []Push
	// OutsideWindow counts pushes that started before the window: a workflow
	// whose fetch was cut by the run limit may lack their runs.
	OutsideWindow int
	// Ambiguous counts pushes where one workflow ran twice (attempt 1 of two
	// runs), such as a pull request closed and reopened on the same commit.
	Ambiguous int
	// Unfinished counts pushes with a run still in progress: its jobs are
	// not read yet, so the push would look finished and fast.
	Unfinished int
	// Cancelled counts pushes with a cancelled run (a newer commit landed):
	// they never had their whole result.
	Cancelled int
	// Incomplete counts pushes with a run that was not read.
	Incomplete int
	// TotalRunnerSeconds is the wall time of every job read, of every push,
	// left out or not, cancelled or not.
	TotalRunnerSeconds float64
	Result             [2]float64 // p50, p95
	RunnerSeconds      [2]float64 // p50, p95 per push
}

// PushOptions say which pushes cannot be measured; the shell finds them.
type PushOptions struct {
	// WindowStart is the newest of the oldest read runs of the workflows
	// whose fetch was cut by the run limit (zero when none was): before it, a
	// push may be missing a run.
	WindowStart time.Time
	// Unfinished are commits with a run still in progress.
	Unfinished []Commit
	// Incomplete are commits with a run of an audited workflow that was not
	// read (see Complete).
	Incomplete []Commit
}

// RunRef is one run GitHub lists for a commit.
type RunRef struct {
	ID         int64
	Workflow   string // the workflow file, such as "unit-test.yaml"
	Status     string
	Conclusion string
}

// Complete reports whether every run GitHub lists for a commit, in an audited
// workflow, was read. A skipped run (a draft) ran nothing, so it need not be
// read; a run still in progress cannot have been.
func Complete(read map[int64]bool, runs []RunRef, audited map[string]bool) bool {
	for _, r := range runs {
		if !audited[r.Workflow] || r.Conclusion == "skipped" {
			continue
		}
		if r.Status != "" && r.Status != "completed" {
			return false
		}
		if !read[r.ID] {
			return false
		}
	}
	return true
}

// Pushes groups jobs by commit and event, and measures each push: when the
// pull request had its whole result, and its runner seconds. A workflow that
// did not run for a push (a paths filter) is not missing. A push is left out,
// and counted, when it has a run still in progress, a cancelled run (it never
// had its whole result), a run that was not read, a start before the window,
// or one workflow that ran twice.
func Pushes(jobs []Job, opt PushOptions) PushSummary {
	unfinished := map[Commit]bool{}
	for _, c := range opt.Unfinished {
		unfinished[c] = true
	}
	incomplete := map[Commit]bool{}
	for _, c := range opt.Incomplete {
		incomplete[c] = true
	}
	type group struct {
		firstRuns map[string]map[int64]bool // workflow -> run ids with an attempt 1
		cancelled bool
		first     time.Time
		last      time.Time
		runner    float64
	}
	groups := map[Commit]*group{}
	var order []Commit
	var out PushSummary
	for _, j := range jobs {
		if j.HeadSHA == "" {
			continue
		}
		k := Commit{j.HeadSHA, j.Event}
		g, ok := groups[k]
		if !ok {
			g = &group{firstRuns: map[string]map[int64]bool{}}
			groups[k] = g
			order = append(order, k)
		}
		// Every job that ran costs runner time, whatever its conclusion.
		g.runner += seconds(j.Started, j.Completed)
		out.TotalRunnerSeconds += seconds(j.Started, j.Completed)
		if j.Attempt != 1 {
			continue
		}
		if j.RunConclusion == "cancelled" {
			g.cancelled = true
		}
		if !finished(j.Conclusion) {
			continue
		}
		if g.firstRuns[j.Workflow] == nil {
			g.firstRuns[j.Workflow] = map[int64]bool{}
		}
		g.firstRuns[j.Workflow][j.RunID] = true
		if g.first.IsZero() || j.RunCreated.Before(g.first) {
			g.first = j.RunCreated
		}
		if j.Completed.After(g.last) {
			g.last = j.Completed
		}
	}
	var results, runner []float64
	for _, k := range order {
		g := groups[k]
		switch {
		case unfinished[k]:
			out.Unfinished++
			continue
		case g.cancelled:
			out.Cancelled++
			continue
		case incomplete[k]:
			out.Incomplete++
			continue
		case g.first.IsZero():
			continue // no finished first-attempt job: nothing to measure
		case !opt.WindowStart.IsZero() && g.first.Before(opt.WindowStart):
			out.OutsideWindow++
			continue
		case slices.ContainsFunc(slices.Collect(maps.Values(g.firstRuns)), func(runs map[int64]bool) bool { return len(runs) > 1 }):
			out.Ambiguous++
			continue
		}
		p := Push{HeadSHA: k.HeadSHA, Event: k.Event, Result: seconds(g.first, g.last), RunnerSeconds: g.runner}
		out.Pushes = append(out.Pushes, p)
		results = append(results, p.Result)
		runner = append(runner, p.RunnerSeconds)
	}
	out.Result = [2]float64{Percentile(results, 50), Percentile(results, 95)}
	out.RunnerSeconds = [2]float64{Percentile(runner, 50), Percentile(runner, 95)}
	return out
}

// RenderPushes prints the push summary and the commits it counted.
func RenderPushes(s PushSummary) string {
	var b []byte
	left := fmt.Sprintf("left out: %d with a run still in progress, %d cancelled, %d with a run that was not read, %d before the window, %d with a workflow that ran twice",
		s.Unfinished, s.Cancelled, s.Incomplete, s.OutsideWindow, s.Ambiguous)
	if len(s.Pushes) == 0 {
		b = fmt.Appendf(b, "no push could be measured (%s)\n", left)
		return string(b)
	}
	b = fmt.Appendf(b, "pushes n=%d (%s)  result %s  runner seconds per push %s  runner seconds of every job read %.0f\n",
		len(s.Pushes), left, pair(s.Result), pair(s.RunnerSeconds), s.TotalRunnerSeconds)
	for _, p := range s.Pushes {
		sha := p.HeadSHA
		if len(sha) > 12 {
			sha = sha[:12]
		}
		b = fmt.Appendf(b, "  %s %-13s result %4.0fs  runner %5.0fs\n", sha, p.Event, p.Result, p.RunnerSeconds)
	}
	return string(b)
}

func pair(v [2]float64) string { return fmt.Sprintf("%.0f/%.0fs", v[0], v[1]) }
