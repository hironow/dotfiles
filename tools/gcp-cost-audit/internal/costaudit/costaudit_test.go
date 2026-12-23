package costaudit

import (
	"slices"
	"strings"
	"testing"
)

const project = "a-project"

// full asks for everything; its answers are an empty project.
func full() Request { return Request{Project: project, Billing: "a-billing", Location: "a-region"} }

func clean() Answers { return Answers{Budgets: []Budget{{DisplayName: "cap"}}} }

// line finds the one line with a name, or fails.
func line(t *testing.T, lines []Line, name string) Line {
	t.Helper()
	var found []Line
	for _, l := range lines {
		if l.Name == name {
			found = append(found, l)
		}
	}
	if len(found) != 1 {
		t.Fatalf("want one line %q, got %+v in %+v", name, found, lines)
	}
	return found[0]
}

func wants(t *testing.T, lines []Line, name, level, detail string) {
	t.Helper()
	if l := line(t, lines, name); l.Level != level || !strings.Contains(l.Detail, detail) {
		t.Errorf("%s: got %+v, want %s with %q", name, l, level, detail)
	}
}

func lacks(t *testing.T, lines []Line, name string) {
	t.Helper()
	if slices.ContainsFunc(lines, func(l Line) bool { return l.Name == name }) {
		t.Errorf("there must be no line %q in %+v", name, lines)
	}
}

func TestRepositories(t *testing.T) {
	policies := func(actions ...string) map[string]Policy {
		out := map[string]Policy{}
		for _, a := range actions {
			out["policy-"+a] = Policy{Action: a}
		}
		return out
	}
	for name, tc := range map[string]struct {
		repo          Repository
		level, detail string
	}{
		"applied":     {Repository{CleanupPolicies: policies("DELETE", "KEEP")}, "OK", "2 policy(ies), DELETE applied"},
		"lower case":  {Repository{CleanupPolicies: policies("Delete")}, "OK", "1 policy(ies), DELETE applied"},
		"no policy":   {Repository{}, "WARN", "no cleanup policy: every version is kept forever"},
		"only a keep": {Repository{CleanupPolicies: policies("KEEP")}, "WARN", "1 policy(ies) but no DELETE"},
		"dry run":     {Repository{CleanupPolicies: policies("DELETE"), CleanupPolicyDryRun: true}, "WARN", "dry run"},
	} {
		tc.repo.Name = "projects/p/locations/l/repositories/images"
		seen := clean()
		seen.Repositories = []Repository{tc.repo}
		t.Run(name, func(t *testing.T) { wants(t, Report(full(), seen), "ar:images", tc.level, tc.detail) })
	}
	wants(t, Report(full(), clean()), "artifact-registry", "OK", "no repository in this project")
}

func TestBuckets(t *testing.T) {
	deletes := &Lifecycle{Rule: []Rule{{Action{Type: "SetStorageClass"}}, {Action{Type: "Delete"}}}}
	soft := func(seconds Scalar) *SoftDelete { return &SoftDelete{RetentionDurationSeconds: seconds} }
	for name, tc := range map[string]struct {
		bucket        Bucket
		level, detail string
		softDetail    string
	}{
		"the key gcloud uses":        {Bucket{Name: "b", LifecycleConfig: deletes}, "OK", "delete lifecycle present", ""},
		"the older key":              {Bucket{Name: "b", Lifecycle: deletes}, "OK", "delete lifecycle present", ""},
		"no lifecycle":               {Bucket{Name: "b"}, "WARN", "no lifecycle rule: objects accumulate forever", ""},
		"a lifecycle without delete": {Bucket{Name: "b", LifecycleConfig: &Lifecycle{Rule: []Rule{{Action{Type: "SetStorageClass"}}}}}, "WARN", "no lifecycle rule", ""},
		"cloud build's default":      {Bucket{Name: project + "_cloudbuild"}, "WARN", "Cloud Build's default source bucket", ""},
		"cloud build's, bounded":     {Bucket{Name: project + "_cloudbuild", LifecycleConfig: deletes}, "OK", "delete lifecycle present", ""},
		"snapshots, unbounded":       {Bucket{Name: "exe-snapshots"}, "OK", "no delete lifecycle, which is correct here", ""},
		"snapshots, bounded":         {Bucket{Name: "exe-snapshots", LifecycleConfig: deletes}, "WARN", "must NOT have a delete lifecycle", ""},
		"soft delete on":             {Bucket{Name: "b", LifecycleConfig: deletes, SoftDeletePolicy: soft("604800")}, "OK", "present", "kept 7 day(s)"},
		"soft delete, older key":     {Bucket{Name: "b", LifecycleConfig: deletes, SoftDeleteOlder: soft("172800")}, "OK", "present", "kept 2 day(s)"},
		"soft delete off":            {Bucket{Name: "b", LifecycleConfig: deletes, SoftDeletePolicy: soft("0")}, "OK", "present", ""},
		"soft delete not named":      {Bucket{Name: "b", LifecycleConfig: deletes, SoftDeletePolicy: soft("")}, "OK", "present", ""},
		"soft delete not a number":   {Bucket{Name: "b", LifecycleConfig: deletes, SoftDeletePolicy: soft("a week")}, "OK", "present", "kept a week second(s)"},
	} {
		t.Run(name, func(t *testing.T) {
			seen := clean()
			seen.Buckets = []Bucket{tc.bucket}
			lines := Report(full(), seen)
			wants(t, lines, "bucket:"+tc.bucket.Name, tc.level, tc.detail)
			if tc.softDetail == "" {
				lacks(t, lines, "soft-delete:"+tc.bucket.Name)
			} else {
				wants(t, lines, "soft-delete:"+tc.bucket.Name, "WARN", tc.softDetail)
			}
		})
	}
	wants(t, Report(full(), clean()), "buckets", "OK", "no bucket in this project")
}

func TestIdleResources(t *testing.T) {
	seen := clean()
	seen.Disks = []Disk{{Name: "orphan", SizeGB: "50"}, {Name: "in-use", SizeGB: "50", Users: []string{"vm"}}}
	seen.Addresses = []Address{{Name: "parked", Status: "RESERVED"}, {Name: "routed", Status: "IN_USE"}}
	seen.SQL = []SQLInstance{{Name: "mothballed", State: "STOPPED", Settings: SQLSettings{DataDiskSizeGB: "10"}}}
	lines := Report(full(), seen)
	wants(t, lines, "disk:orphan", "WARN", "50 GiB attached to nothing")
	wants(t, lines, "address:parked", "WARN", "reserved and unused")
	wants(t, lines, "sql:mothballed", "WARN", "state STOPPED: an instance bills for its 10 GiB disk")
	lacks(t, lines, "disk:in-use")
	lacks(t, lines, "address:routed")
	lacks(t, lines, "idle-resources")

	seen = clean()
	seen.Disks, seen.SQL = []Disk{{Name: "d"}}, []SQLInstance{{Name: "s"}}
	lines = Report(full(), seen)
	wants(t, lines, "disk:d", "WARN", "? GiB attached")
	wants(t, lines, "sql:s", "WARN", "state ?: an instance bills for its ? GiB")
}

func TestNothingIdleNamesOnlyWhatWasRead(t *testing.T) {
	for _, tc := range []struct {
		blind  []Probe
		detail string
	}{
		{nil, "no idle disk, address or SQL instance"},
		{[]Probe{SQL}, "no idle disk or address"},
		{[]Probe{Disks}, "no idle address or SQL instance"},
		{[]Probe{Addresses, SQL}, "no idle disk"},
	} {
		seen := clean()
		seen.Unreadable = tc.blind
		if l := line(t, Report(full(), seen), "idle-resources"); l.Level != "OK" || l.Detail != tc.detail {
			t.Errorf("%v: got %+v, want %q", tc.blind, l, tc.detail)
		}
	}
	seen := clean()
	seen.Unreadable = []Probe{Disks, Addresses, SQL}
	lacks(t, Report(full(), seen), "idle-resources")
}

func TestABlindProbeCostsOnlyItself(t *testing.T) {
	for probe, tc := range map[Probe]struct{ name, command string }{
		Repositories: {"artifact-registry", "`gcloud artifacts repositories list`"},
		Buckets:      {"buckets", "`gcloud storage buckets list`"},
		Disks:        {"disks", "`gcloud compute disks list`"},
		Addresses:    {"addresses", "`gcloud compute addresses list`"},
		SQL:          {"sql", "`gcloud sql instances list`"},
		Clusters:     {"gke", "`gcloud container clusters list`"},
		Schedulers:   {"scheduler", "`gcloud scheduler jobs list`"},
		Budgets:      {"budget", "`gcloud billing budgets list`"},
	} {
		seen := clean()
		seen.Unreadable = []Probe{probe}
		lines := Report(full(), seen)
		wants(t, lines, tc.name, "WARN", tc.command+" could not be read")
		if warns := count(lines); warns != 1 {
			t.Errorf("%s: %d warnings: %+v", tc.name, warns, lines)
		}
	}
	seen := clean()
	seen.Unreadable = []Probe{SQL}
	seen.Disks = []Disk{{Name: "orphan"}}
	wants(t, Report(full(), seen), "disk:orphan", "WARN", "attached to nothing")
}

func count(lines []Line) int {
	n := 0
	for _, l := range lines {
		if l.Level == "WARN" {
			n++
		}
	}
	return n
}

func TestBudgets(t *testing.T) {
	seen := clean()
	seen.Budgets = []Budget{{DisplayName: "exe"}, {}}
	wants(t, Report(full(), seen), "budget", "OK", "2 budget(s): exe, ?")
	wants(t, Report(full(), Answers{}), "budget", "WARN", "no budget on this billing account")
}

func TestClusters(t *testing.T) {
	seen := clean()
	seen.Clusters = []Cluster{{Name: "awake", CurrentNodeCount: 2, NodePools: make([]struct{}, 2)}, {Name: "asleep", NodePools: make([]struct{}, 1)}}
	lines := Report(full(), seen)
	wants(t, lines, "gke:awake", "WARN", "2 node(s) up across 2 pool(s): billed per hour")
	wants(t, lines, "gke:asleep", "OK", "0 nodes up, 1 pool(s) declared")
	wants(t, Report(full(), clean()), "gke", "OK", "no cluster in this project")
}

func TestSchedulers(t *testing.T) {
	seen := clean()
	seen.Schedulers = []Job{
		{Name: "projects/p/locations/l/jobs/stop", State: "ENABLED", Status: JobStatus{Code: 2}},
		{Name: "projects/p/locations/l/jobs/wake", State: "ENABLED"},
		{Name: "projects/p/locations/l/jobs/paused", State: "PAUSED"},
		{Name: "projects/p/locations/l/jobs/strange"},
	}
	lines := Report(full(), seen)
	wants(t, lines, "scheduler:stop", "WARN", "last attempt failed (status code 2)")
	wants(t, lines, "scheduler:wake", "OK", "enabled, last attempt clean")
	wants(t, lines, "scheduler:paused", "WARN", "state PAUSED, not ENABLED")
	wants(t, lines, "scheduler:strange", "WARN", "state ?, not ENABLED")
	wants(t, Report(full(), clean()), "scheduler", "OK", "no scheduler job in this project")
}

func TestAMissingFlagIsNotAPass(t *testing.T) {
	lines := Report(Request{Project: project}, Answers{})
	wants(t, lines, "scheduler", "WARN", "not verified: pass --location")
	wants(t, lines, "budget", "WARN", "not verified: pass --billing-account")
	if count(lines) != 2 {
		t.Errorf("got %+v", lines)
	}
	summary, clear := Summary(lines)
	if clear || !strings.HasSuffix(summary, "6 check(s), 2 unbounded or not verified.") {
		t.Errorf("got %v, %q", clear, summary)
	}
}

func TestSummary(t *testing.T) {
	lines := Report(full(), clean())
	summary, clear := Summary(lines)
	if !clear || summary != "6 check(s), 0 unbounded or not verified." {
		t.Errorf("got %v, %q", clear, summary)
	}
	if got := (Line{"OK", "gke", "x"}).String(); got != "OK   gke - x" {
		t.Errorf("got %q", got)
	}
}

func TestQueriesOnlyReadAndNeverPrompt(t *testing.T) {
	queries := full().Queries()
	if len(queries) != 8 {
		t.Fatalf("%d queries", len(queries))
	}
	all := [][]string{full().Describe("projects/p/locations/l/repositories/r")}
	for _, q := range queries {
		all = append(all, q.Args)
	}
	for _, args := range all {
		verb := args[2]
		if verb != "list" && verb != "describe" {
			t.Errorf("%q does not only read", args)
		}
		if !slices.Contains(args, "--quiet") {
			t.Errorf("%q can prompt, and a yes would enable an API", args)
		}
		if !slices.Contains(args, "--format=json") {
			t.Errorf("%q gives no JSON", args)
		}
		if i := slices.Index(args, "--project"); (i < 0 || args[i+1] != project) && !slices.Contains(args, "--billing-account") {
			t.Errorf("%q names no project", args)
		}
	}
}

func TestQueriesNeedTheirFlags(t *testing.T) {
	probes := func(r Request) []Probe {
		var out []Probe
		for _, q := range r.Queries() {
			out = append(out, q.Probe)
		}
		return out
	}
	base := []Probe{Repositories, Buckets, Disks, Addresses, SQL, Clusters}
	if got := probes(Request{Project: project}); !slices.Equal(got, base) {
		t.Errorf("got %v", got)
	}
	if got := probes(Request{Project: project, Location: "l"}); !slices.Equal(got, append(slices.Clone(base), Schedulers)) {
		t.Errorf("got %v", got)
	}
	if got := probes(Request{Project: project, Billing: "b"}); !slices.Equal(got, append(slices.Clone(base), Budgets)) {
		t.Errorf("got %v", got)
	}
	for _, q := range full().Queries() {
		want := map[Probe]string{Schedulers: "--location a-region", Budgets: "--billing-account a-billing"}[q.Probe]
		if !strings.Contains(strings.Join(q.Args, " "), want) {
			t.Errorf("%q lacks %q", q.Args, want)
		}
	}
}

func TestDescribe(t *testing.T) {
	want := "artifacts repositories describe images --location asia-northeast1 --project a-project --quiet --format=json"
	if got := strings.Join(full().Describe("projects/a-project/locations/asia-northeast1/repositories/images"), " "); got != want {
		t.Errorf("got %q", got)
	}
	for _, resource := range []string{"images", "projects/p/locations"} {
		if got := full().Describe(resource); got[3] != basename(resource) || got[5] != "" {
			t.Errorf("%s: got %q", resource, got)
		}
	}
}

func TestScalar(t *testing.T) {
	for in, want := range map[string]Scalar{`"604800"`: "604800", `604800`: "604800", `null`: "", `"a week"`: "a week"} {
		var got Scalar
		if err := got.UnmarshalJSON([]byte(in)); err != nil || got != want {
			t.Errorf("%s: %q, %v", in, got, err)
		}
	}
	for _, in := range []string{`{}`, `[1]`, `true`} {
		var got Scalar
		if err := got.UnmarshalJSON([]byte(in)); err == nil {
			t.Errorf("%s became %q", in, got)
		}
	}
}

func TestNewRequest(t *testing.T) {
	for _, want := range []Request{
		{"a-project", "", ""},
		{"example.com:legacy", "billingAccounts/0A_1.b", "asia-northeast1"},
	} {
		if r, err := NewRequest(want.Project, want.Billing, want.Location); err != nil || r != want {
			t.Errorf("%+v: %+v, %v", want, r, err)
		}
	}
	// On Windows gcloud is a batch file, and cmd.exe reads its arguments again.
	for _, bad := range []Request{
		{"", "", ""},
		{"--location", "", ""},
		{"a&b", "", ""},
		{"a project", "", ""},
		{"p", "--location", ""},
		{"p", "%PATH%", ""},
		{"p", "", "--billing-account"},
		{"p", "", `l"`},
	} {
		if r, err := NewRequest(bad.Project, bad.Billing, bad.Location); err == nil {
			t.Errorf("%+v became %+v", bad, r)
		}
	}
}

func TestAPartOfAnAnswerIsNotJudged(t *testing.T) {
	seen := Answers{
		Repositories: make([]Repository, 1), Buckets: make([]Bucket, 1), Disks: make([]Disk, 1),
		Addresses: []Address{{Status: "RESERVED"}}, SQL: make([]SQLInstance, 1), Clusters: make([]Cluster, 1),
		Schedulers: make([]Job, 1), Budgets: make([]Budget, 1), Unreadable: probes(),
	}
	lines := Report(full(), seen)
	for _, l := range lines {
		if !strings.HasSuffix(l.Detail, "the identity may lack the role") {
			t.Errorf("judged a part: %s", l)
		}
	}
	if len(lines) != len(probes()) {
		t.Errorf("%d lines", len(lines))
	}
}
