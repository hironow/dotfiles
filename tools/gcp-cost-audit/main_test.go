package main

import (
	"maps"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/gcp-cost-audit/fake"
)

// clean is a project in which everything has a bound.
func clean() fake.Gcloud {
	return fake.Gcloud{
		"artifacts repositories list":            `[{"name": "projects/p/locations/l/repositories/images", "sizeBytes": "1"}]`,
		"artifacts repositories describe images": `{"cleanupPolicies": {"old": {"action": "DELETE"}}}`,
		"storage buckets list":                   `[{"name": "logs", "lifecycle_config": {"rule": [{"action": {"type": "Delete"}}]}, "soft_delete_policy": {"retentionDurationSeconds": "0"}}]`,
		"compute disks list":                     `[{"name": "boot", "sizeGb": "10", "users": ["vm"]}]`,
		"compute addresses list":                 ``,
		"sql instances list":                     `[]`,
		"container clusters list":                `[{"name": "c", "nodePools": [{"name": "default"}]}]`,
		"scheduler jobs list":                    `[{"name": "projects/p/locations/l/jobs/stop", "state": "ENABLED", "status": {}}]`,
		"billing budgets list":                   `[{"displayName": "monthly", "amount": {"specifiedAmount": {"units": "10"}}}]`,
	}
}

func audit(answers fake.Gcloud, args ...string) (code int, stdout, stderr string) {
	var out, err strings.Builder
	code = run(args, answers, &out, &err)
	return code, out.String(), err.String()
}

func TestAProjectWithBounds(t *testing.T) {
	want := `OK   ar:images - 1 policy(ies), DELETE applied
OK   bucket:logs - delete lifecycle present
OK   idle-resources - no idle disk, address or SQL instance
OK   budget - 1 budget(s): monthly
OK   gke:c - 0 nodes up, 1 pool(s) declared
OK   scheduler:stop - enabled, last attempt clean

6 check(s), 0 unbounded or not verified.
`
	code, stdout, stderr := audit(clean(), "p", "--billing-account", "b", "--location=l")
	if code != 0 || stdout != want || stderr != "" {
		t.Errorf("exit %d, stderr %q, stdout\n%s", code, stderr, stdout)
	}
}

func TestAMissingFlagIsAWarning(t *testing.T) {
	code, stdout, _ := audit(clean(), "p")
	if code != 1 || strings.Count(stdout, "not verified: pass --") != 2 {
		t.Errorf("exit %d, stdout\n%s", code, stdout)
	}
}

// Every way in which a probe can stay blind must show as a warning.
func TestABlindProbeIsAWarning(t *testing.T) {
	for command, line := range map[string]string{
		"artifacts repositories list":            "artifact-registry",
		"artifacts repositories describe images": "artifact-registry",
		"storage buckets list":                   "buckets",
		"compute disks list":                     "disks",
		"compute addresses list":                 "addresses",
		"sql instances list":                     "sql",
		"container clusters list":                "gke",
		"scheduler jobs list":                    "scheduler",
		"billing budgets list":                   "budget",
	} {
		silent, broken, odd := clean(), clean(), clean()
		delete(silent, command)
		broken[command] = `[{"name": `
		odd[command] = `"no list"`
		for name, answers := range map[string]fake.Gcloud{"silent": silent, "broken": broken, "odd": odd} {
			code, stdout, _ := audit(maps.Clone(answers), "p", "--billing-account", "b", "--location", "l")
			if code != 1 || !strings.Contains(stdout, "WARN "+line+" - `gcloud ") || !strings.HasSuffix(stdout, ", 1 unbounded or not verified.\n") {
				t.Errorf("%s, %s: exit %d, stdout\n%s", command, name, code, stdout)
			}
		}
	}
}

func TestUsage(t *testing.T) {
	for _, args := range [][]string{
		{},
		{"--location", "l"},
		{"p", "--region", "l"},
		{"p", "l"},
		{"p", "--location"},
		{"p", "--location", "--billing-account", "b"},
	} {
		if code, stdout, stderr := audit(clean(), args...); code != 2 || stdout != "" || !strings.Contains(stderr, "usage: gcp-cost-audit PROJECT") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, stdout, stderr)
		}
	}
	if code, _, stderr := audit(clean(), "p", "--help"); code != 0 || !strings.Contains(stderr, "usage: gcp-cost-audit PROJECT") {
		t.Errorf("--help: exit %d, stderr %q", code, stderr)
	}
}
