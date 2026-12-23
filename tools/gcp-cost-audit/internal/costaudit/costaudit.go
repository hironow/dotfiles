// Package costaudit decides which parts of a GCP project bill without a bound,
// from the JSON that gcloud's list commands print.
package costaudit

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Line is one finding, in the doctor's format.
type Line struct{ Level, Name, Detail string }

func (l Line) String() string { return fmt.Sprintf("%-4s %s - %s", l.Level, l.Name, l.Detail) }

func ok(name, detail string) Line { return Line{"OK", name, detail} }

func warn(name, format string, args ...any) Line {
	return Line{"WARN", name, fmt.Sprintf(format, args...)}
}

// Request says what to audit. Without a billing account or a location, the
// probe that needs it does not run.
type Request struct{ Project, Billing, Location string }

// NewRequest needs a project, and takes only the characters of an id: on
// Windows gcloud is a batch file, and cmd.exe reads its arguments again.
func NewRequest(project, billing, location string) (Request, error) {
	if project == "" {
		return Request{}, errors.New("the first argument is the project id")
	}
	for _, id := range []string{project, billing, location} {
		if strings.HasPrefix(id, "-") || strings.ContainsFunc(id, notInID) {
			return Request{}, fmt.Errorf("%q is not an id", id)
		}
	}
	return Request{project, billing, location}, nil
}

func notInID(r rune) bool {
	return !strings.ContainsRune("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._:/", r)
}

// Probe names one gcloud question, by the line that reports it.
type Probe string

// The probes, one for each kind of thing that can bill.
const (
	Repositories Probe = "artifact-registry"
	Buckets      Probe = "buckets"
	Disks        Probe = "disks"
	Addresses    Probe = "addresses"
	SQL          Probe = "sql"
	Clusters     Probe = "gke"
	Schedulers   Probe = "scheduler"
	Budgets      Probe = "budget"
)

func probes() []Probe {
	return []Probe{Repositories, Buckets, Disks, Addresses, SQL, Clusters, Schedulers, Budgets}
}

func (p Probe) command() string {
	return map[Probe]string{
		Repositories: "artifacts repositories list",
		Buckets:      "storage buckets list",
		Disks:        "compute disks list",
		Addresses:    "compute addresses list",
		SQL:          "sql instances list",
		Clusters:     "container clusters list",
		Schedulers:   "scheduler jobs list",
		Budgets:      "billing budgets list",
	}[p]
}

// Query is one gcloud call.
type Query struct {
	Probe Probe
	Args  []string
}

// quiet keeps gcloud from asking whether it should enable an API that is off:
// an audit must not be one keystroke away from that.
func quiet(command string, args ...string) []string {
	return slices.Concat(strings.Fields(command), args, []string{"--quiet", "--format=json"})
}

// Queries are the calls that the request allows. Each of them only lists.
func (r Request) Queries() []Query {
	var out []Query
	for _, p := range probes() {
		if !r.asks(p) {
			continue
		}
		switch p {
		case Schedulers:
			out = append(out, Query{p, quiet(p.command(), "--location", r.Location, "--project", r.Project)})
		case Budgets:
			out = append(out, Query{p, quiet(p.command(), "--billing-account", r.Billing)})
		case Repositories, Buckets, Disks, Addresses, SQL, Clusters:
			out = append(out, Query{p, quiet(p.command(), "--project", r.Project)})
		}
	}
	return out
}

func (r Request) asks(p Probe) bool {
	return (p != Schedulers || r.Location != "") && (p != Budgets || r.Billing != "")
}

// Describe reads one repository, given by its resource name. The list leaves
// the cleanup policies out; without this call every repository looks unbounded.
func (r Request) Describe(resource string) []string {
	_, rest, _ := strings.Cut(resource, "/locations/")
	location, _, _ := strings.Cut(rest, "/")
	return quiet("artifacts repositories describe", basename(resource), "--location", location, "--project", r.Project)
}

func basename(resource string) string {
	return resource[strings.LastIndex(resource, "/")+1:]
}

// Scalar is a value that gcloud prints as a string or as a number.
type Scalar string

// UnmarshalJSON takes a string, a number or null, and nothing else.
func (s *Scalar) UnmarshalJSON(raw []byte) error {
	text := string(raw)
	if text == "null" {
		*s = ""
		return nil
	}
	if inner, found := strings.CutPrefix(text, `"`); found {
		*s = Scalar(strings.TrimSuffix(inner, `"`))
		return nil
	}
	if _, err := strconv.ParseFloat(text, 64); err != nil {
		return fmt.Errorf("neither a string nor a number: %w", err)
	}
	*s = Scalar(text)
	return nil
}

func orUnknown[T ~string](value T) string {
	if value == "" {
		return "?"
	}
	return string(value)
}

// The answers hold only what the audit reads.
type (
	// Repository is an Artifact Registry repository, as describe prints it.
	Repository struct {
		Name                string            `json:"name"`
		CleanupPolicies     map[string]Policy `json:"cleanupPolicies"`
		CleanupPolicyDryRun bool              `json:"cleanupPolicyDryRun"`
	}
	// Policy is one cleanup policy.
	Policy struct {
		Action string `json:"action"`
	}
	// Bucket is a Cloud Storage bucket. gcloud storage writes snake case; the
	// older surfaces wrote camel case.
	Bucket struct {
		Name             string      `json:"name"`
		LifecycleConfig  *Lifecycle  `json:"lifecycle_config"`
		Lifecycle        *Lifecycle  `json:"lifecycle"`
		SoftDeletePolicy *SoftDelete `json:"soft_delete_policy"`
		SoftDeleteOlder  *SoftDelete `json:"softDeletePolicy"`
	}
	// Lifecycle is a bucket's list of rules.
	Lifecycle struct {
		Rule []Rule `json:"rule"`
	}
	// Rule is one lifecycle rule.
	Rule struct {
		Action Action `json:"action"`
	}
	// Action is what a lifecycle rule does.
	Action struct {
		Type string `json:"type"`
	}
	// SoftDelete keeps deleted objects for a while.
	SoftDelete struct {
		RetentionDurationSeconds Scalar `json:"retentionDurationSeconds"`
	}
	// Disk is a persistent disk.
	Disk struct {
		Name   string   `json:"name"`
		SizeGB Scalar   `json:"sizeGb"`
		Users  []string `json:"users"`
	}
	// Address is a static IP address.
	Address struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	}
	// SQLInstance is a Cloud SQL instance.
	SQLInstance struct {
		Name     string      `json:"name"`
		State    string      `json:"state"`
		Settings SQLSettings `json:"settings"`
	}
	// SQLSettings holds the size that a stopped instance still bills.
	SQLSettings struct {
		DataDiskSizeGB Scalar `json:"dataDiskSizeGb"`
	}
	// Cluster is a GKE cluster.
	Cluster struct {
		Name             string     `json:"name"`
		CurrentNodeCount int        `json:"currentNodeCount"`
		NodePools        []struct{} `json:"nodePools"`
	}
	// Job is a Cloud Scheduler job.
	Job struct {
		Name   string    `json:"name"`
		State  string    `json:"state"`
		Status JobStatus `json:"status"`
	}
	// JobStatus is the result of a job's last attempt.
	JobStatus struct {
		Code int `json:"code"`
	}
	// Budget is a billing budget.
	Budget struct {
		DisplayName string `json:"displayName"`
	}
)

// Answers are what the probes found. Unreadable names the probes that gave no
// answer: an API that is off, or a role that is missing. What such a probe left
// behind is only a part, and Report does not judge it.
type Answers struct {
	Repositories []Repository
	Buckets      []Bucket
	Disks        []Disk
	Addresses    []Address
	SQL          []SQLInstance
	Clusters     []Cluster
	Schedulers   []Job
	Budgets      []Budget
	Unreadable   []Probe
}

// Report judges every probe on its own. What was not asked or could not be read
// is a warning, because an audit that did not look must not say "clean".
func Report(r Request, seen Answers) []Line {
	read := func(p Probe) bool { return r.asks(p) && !slices.Contains(seen.Unreadable, p) }
	var lines []Line
	if !r.asks(Schedulers) {
		lines = append(lines, warn(string(Schedulers), "not verified: pass --location, which `gcloud scheduler jobs list` requires"))
	}
	for _, p := range probes() {
		if r.asks(p) && !read(p) {
			lines = append(lines, warn(string(p), "`gcloud %s` could not be read: the API may be disabled or the identity may lack the role", p.command()))
		}
	}
	if read(Repositories) {
		lines = append(lines, repositories(seen.Repositories)...)
	}
	if read(Buckets) {
		lines = append(lines, buckets(seen.Buckets, r.Project)...)
	}
	lines = append(lines, idle(seen, read(Disks), read(Addresses), read(SQL))...)
	if !r.asks(Budgets) {
		lines = append(lines, warn(string(Budgets), "not verified: pass --billing-account to look (find it with `gcloud billing projects describe <project> --format='value(billingAccountName)'`; the id is an argument, never a tracked value)"))
	}
	if read(Budgets) {
		lines = append(lines, budgets(seen.Budgets))
	}
	if read(Clusters) {
		lines = append(lines, clusters(seen.Clusters)...)
	}
	if read(Schedulers) {
		lines = append(lines, schedulers(seen.Schedulers)...)
	}
	return lines
}

// repositories needs a DELETE policy that is applied. A KEEP alone is a floor,
// not a cap, and a dry run deletes nothing.
func repositories(found []Repository) []Line {
	if len(found) == 0 {
		return []Line{ok(string(Repositories), "no repository in this project")}
	}
	var lines []Line
	for _, repo := range found {
		name, policies := "ar:"+orUnknown(basename(repo.Name)), len(repo.CleanupPolicies)
		deletes := false
		for _, policy := range repo.CleanupPolicies {
			deletes = deletes || strings.EqualFold(policy.Action, "DELETE")
		}
		switch {
		case policies == 0:
			lines = append(lines, warn(name, "no cleanup policy: every version is kept forever"))
		case !deletes:
			lines = append(lines, warn(name, "%d policy(ies) but no DELETE: a KEEP-only repository deletes nothing, forever", policies))
		case repo.CleanupPolicyDryRun:
			lines = append(lines, warn(name, "policies are in dry run: they report, delete nothing"))
		default:
			lines = append(lines, ok(name, fmt.Sprintf("%d policy(ies), DELETE applied", policies)))
		}
	}
	return lines
}

func (b Bucket) bounded() bool {
	for _, lifecycle := range []*Lifecycle{b.LifecycleConfig, b.Lifecycle} {
		if lifecycle != nil && slices.ContainsFunc(lifecycle.Rule, func(r Rule) bool { return strings.EqualFold(r.Action.Type, "delete") }) {
			return true
		}
	}
	return false
}

// kept says how long deleted objects stay as billed storage, or "".
func (b Bucket) kept() string {
	for _, policy := range []*SoftDelete{b.SoftDeletePolicy, b.SoftDeleteOlder} {
		if policy == nil || policy.RetentionDurationSeconds == "" {
			continue
		}
		seconds, err := strconv.Atoi(string(policy.RetentionDurationSeconds))
		if err != nil {
			return string(policy.RetentionDurationSeconds) + " second(s)"
		}
		if seconds != 0 {
			return strconv.Itoa(seconds/86400) + " day(s)"
		}
	}
	return ""
}

// buckets needs a delete lifecycle, except on snapshots: a rule cannot tell a
// referenced snapshot from an abandoned one, and a suspended task needs its own.
func buckets(found []Bucket, project string) []Line {
	if len(found) == 0 {
		return []Line{ok(string(Buckets), "no bucket in this project")}
	}
	var lines []Line
	for _, bucket := range found {
		if kept := bucket.kept(); kept != "" {
			lines = append(lines, warn("soft-delete:"+bucket.Name, "deleted objects are kept %s as billed storage; set soft_delete_policy deliberately or to 0", kept))
		}
		name, snapshots := "bucket:"+orUnknown(bucket.Name), strings.Contains(bucket.Name, "snapshot")
		switch bounded := bucket.bounded(); {
		case snapshots && bounded:
			lines = append(lines, warn(name, "a snapshot bucket must NOT have a delete lifecycle: a rule cannot tell a referenced snapshot from an abandoned one"))
		case snapshots:
			lines = append(lines, ok(name, "no delete lifecycle, which is correct here"))
		case bounded:
			lines = append(lines, ok(name, "delete lifecycle present"))
		case bucket.Name == project+"_cloudbuild":
			lines = append(lines, warn(name, "no lifecycle: this is Cloud Build's default source bucket, created on the first build and never pruned"))
		default:
			lines = append(lines, warn(name, "no lifecycle rule: objects accumulate forever"))
		}
	}
	return lines
}

// idle finds what bills while nothing uses it. When there is none, it names
// only the kinds that were read.
func idle(seen Answers, disks, addresses, sql bool) []Line {
	var lines []Line
	var kinds []string
	if disks {
		kinds = append(kinds, "disk")
		for _, disk := range seen.Disks {
			if len(disk.Users) == 0 {
				lines = append(lines, warn("disk:"+orUnknown(basename(disk.Name)), "%s GiB attached to nothing, billed monthly", orUnknown(disk.SizeGB)))
			}
		}
	}
	if addresses {
		kinds = append(kinds, "address")
		for _, address := range seen.Addresses {
			if strings.EqualFold(address.Status, "RESERVED") {
				lines = append(lines, warn("address:"+orUnknown(basename(address.Name)), "reserved and unused, which is the case that is charged"))
			}
		}
	}
	if sql {
		kinds = append(kinds, "SQL instance")
		for _, instance := range seen.SQL {
			lines = append(lines, warn("sql:"+orUnknown(basename(instance.Name)), "state %s: an instance bills for its %s GiB disk and its backups even STOPPED", orUnknown(instance.State), orUnknown(instance.Settings.DataDiskSizeGB)))
		}
	}
	if len(lines) > 0 || len(kinds) == 0 {
		return lines
	}
	last := len(kinds) - 1
	names := kinds[last]
	if last > 0 {
		names = strings.Join(kinds[:last], ", ") + " or " + names
	}
	return []Line{ok("idle-resources", "no idle "+names)}
}

// budgets wants one: only a budget notices a drip that nobody looks at.
func budgets(found []Budget) Line {
	if len(found) == 0 {
		return warn(string(Budgets), "no budget on this billing account")
	}
	var names []string
	for _, budget := range found {
		names = append(names, orUnknown(budget.DisplayName))
	}
	return ok(string(Budgets), fmt.Sprintf("%d budget(s): %s", len(found), strings.Join(names, ", ")))
}

func clusters(found []Cluster) []Line {
	if len(found) == 0 {
		return []Line{ok(string(Clusters), "no cluster in this project")}
	}
	var lines []Line
	for _, cluster := range found {
		name, pools := "gke:"+orUnknown(basename(cluster.Name)), len(cluster.NodePools)
		if cluster.CurrentNodeCount == 0 {
			lines = append(lines, ok(name, fmt.Sprintf("0 nodes up, %d pool(s) declared", pools)))
			continue
		}
		lines = append(lines, warn(name, "%d node(s) up across %d pool(s): billed per hour", cluster.CurrentNodeCount, pools))
	}
	return lines
}

// schedulers wants every job enabled and its last attempt clean: a job is often
// the only thing that turns something off, and it fails in silence.
func schedulers(found []Job) []Line {
	if len(found) == 0 {
		return []Line{ok(string(Schedulers), "no scheduler job in this project")}
	}
	var lines []Line
	for _, job := range found {
		name, state := "scheduler:"+orUnknown(basename(job.Name)), strings.ToUpper(orUnknown(job.State))
		switch {
		case state != "ENABLED":
			lines = append(lines, warn(name, "state %s, not ENABLED", state))
		case job.Status.Code != 0:
			lines = append(lines, warn(name, "last attempt failed (status code %d)", job.Status.Code))
		default:
			lines = append(lines, ok(name, "enabled, last attempt clean"))
		}
	}
	return lines
}

// Summary counts the warnings. The audit is clear only when there is none.
func Summary(lines []Line) (text string, clear bool) {
	warnings := 0
	for _, l := range lines {
		if l.Level == "WARN" {
			warnings++
		}
	}
	return fmt.Sprintf("%d check(s), %d unbounded or not verified.", len(lines), warnings), warnings == 0
}
