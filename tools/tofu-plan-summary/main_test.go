package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// attributeValue stands for a project id or an email in a real plan. No output
// may ever hold it.
const attributeValue = "zz-synthetic-attribute-value"

const twoChanges = `{
  "format_version": "1.2",
  "variables": {"project": {"value": "` + attributeValue + `"}},
  "resource_changes": [
    {"address": "google_storage_bucket.ops", "mode": "managed", "type": "google_storage_bucket", "name": "ops",
     "change": {"actions": ["create"], "before": null, "after": {"name": "` + attributeValue + `"}}},
    {"address": "google_container_cluster.exe", "mode": "managed", "type": "google_container_cluster", "name": "exe",
     "change": {"actions": ["update"], "before": {"n": "` + attributeValue + `"}, "after": {"actions": ["` + attributeValue + `"]}}}
  ]
}`

func summarize(t *testing.T, plan string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errs strings.Builder
	code = run(args, strings.NewReader(plan), &out, &errs)
	if strings.Contains(out.String()+errs.String(), attributeValue) {
		t.Fatalf("an attribute value reached the output:\n%s%s", out.String(), errs.String())
	}
	return code, out.String(), errs.String()
}

func reviewedFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "expected.txt")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRunPrintsTheSummaryAndHoldsTheRequirements(t *testing.T) {
	for _, c := range []struct {
		name   string
		args   []string
		code   int
		stderr string
	}{
		{"no requirement", nil, 0, ""},
		{"reviewed list", []string{"--expect-changes", reviewedFile(t, "+ google_storage_bucket.ops\n~ google_container_cluster.exe\n")}, 0, ""},
		{"prefixes repeat", []string{"--expect-prefix", "ops", "--expect-prefix=exe"}, 0, ""},
		{"one prefix", []string{"--expect-prefix", "ops"}, 1, "    google_container_cluster.exe\n"},
		{"creates only", []string{"--creates-only"}, 1, "    ~ google_container_cluster.exe\n"},
		{"reviewed list misses one", []string{"--expect-changes", reviewedFile(t, "+ google_storage_bucket.ops\n")}, 1, "    ~ google_container_cluster.exe\n"},
		{"no such list", []string{"--expect-changes", filepath.Join(t.TempDir(), "nope.txt")}, 1, "nope.txt"},
		{"an empty file name", []string{"--expect-changes", ""}, 1, "--expect-changes"},
	} {
		t.Run(c.name, func(t *testing.T) {
			code, stdout, stderr := summarize(t, twoChanges, c.args...)
			if code != c.code || !strings.HasPrefix(stdout, "plan summary: 2 resource change(s)") {
				t.Errorf("code = %d, stdout = %q", code, stdout)
			}
			if c.code == 0 && stderr != "" {
				t.Errorf("stderr = %q, want nothing", stderr)
			}
			if c.code != 0 && (!strings.HasPrefix(stderr, "tofu-plan-summary: FAILED\n  - ") || !strings.Contains(stderr, c.stderr)) {
				t.Errorf("stderr = %q, want %q", stderr, c.stderr)
			}
		})
	}
}

func TestRunAcceptsAPlanWithoutChanges(t *testing.T) {
	for _, plan := range []string{`{"format_version": "1.2"}`, `{"resource_changes": []}`} {
		if code, stdout, stderr := summarize(t, plan, "--creates-only"); code != 0 || !strings.Contains(stdout, "0 resource change(s)") {
			t.Errorf("%s: code = %d, stdout = %q, stderr = %q", plan, code, stdout, stderr)
		}
	}
}

func TestRunStopsOnAPlanItCannotRead(t *testing.T) {
	for name, plan := range map[string]string{
		"nothing":              "",
		"not JSON":             attributeValue,
		"cut off":              twoChanges[:len(twoChanges)-3],
		"null":                 "null",
		"an array":             `["` + attributeValue + `"]`,
		"a string":             `"` + attributeValue + `"`,
		"changes of one type":  `{"resource_changes": "` + attributeValue + `"}`,
		"a null change":        `{"resource_changes": [null]}`,
		"an address of number": `{"resource_changes": [{"address": 1, "type": "a", "name": "b", "change": {"actions": ["create"]}}]}`,
		"no actions":           `{"resource_changes": [{"address": "a.b", "type": "a", "name": "b", "change": {"after": "` + attributeValue + `"}}]}`,
	} {
		t.Run(name, func(t *testing.T) {
			code, stdout, stderr := summarize(t, plan, "--creates-only")
			if code != 2 || stdout != "" || !strings.HasPrefix(stderr, "tofu-plan-summary: ") {
				t.Errorf("code = %d, stdout = %q, stderr = %q", code, stdout, stderr)
			}
		})
	}
}

func TestRunRefusesArgumentsItDoesNotKnow(t *testing.T) {
	for _, args := range [][]string{{"--creates"}, {"tailnet.tfplan", "--creates-only"}, {"--expect-changes"}} {
		if code, stdout, stderr := summarize(t, twoChanges, args...); code != 2 || stdout != "" || stderr == "" {
			t.Errorf("%q: code = %d, stdout = %q, stderr = %q", args, code, stdout, stderr)
		}
	}
	if code, _, stderr := summarize(t, "", "--help"); code != 0 || !strings.Contains(stderr, "expect-changes") {
		t.Errorf("--help: code = %d, stderr = %q", code, stderr)
	}
}
