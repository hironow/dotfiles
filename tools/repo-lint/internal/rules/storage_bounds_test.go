package rules

import (
	"fmt"
	"strings"
	"testing"
)

const boundedStack = "tofu/exe-test/main.tf"

const (
	keepTagged = `  cleanup_policies {
    id     = "keep-inuse"
    action = "KEEP"
    condition {
      tag_state = "TAGGED"
    }
  }
`
	// A KEEP with neither a condition nor a floor: it keeps nothing in
	// particular, so it is no reason to call the repository floor-bound.
	keepBare = `  cleanup_policies {
    id     = "keep-all"
    action = "KEEP"
  }
`
	keepRecent = `  cleanup_policies {
    id     = "keep-recent"
    action = "KEEP"
    most_recent_versions { keep_count = 2 }
  }
`
	deleteOld = `  cleanup_policies {
    id     = "delete-stale"
    action = "DELETE"
    condition {
      older_than = "1209600s"
    }
  }
`
	boundedRepository = `resource "google_artifact_registry_repository" "task" {
  repository_id          = "exe-task"
  cleanup_policy_dry_run = false
` + keepTagged + keepRecent + deleteOld + "}\n"

	deleteRule = `  lifecycle_rule {
    action {
      type = "Delete"
    }
    condition {
      age = 30
    }
  }
`
	generationRule = `  lifecycle_rule {
    action {
      type = "Delete"
    }
    condition {
      num_newer_versions = 5
    }
  }
`
	versioning = `  versioning {
    enabled = true
  }
`
	storageClassRule = `  lifecycle_rule {
    action {
      type = "SetStorageClass"
    }
    condition {
      age = 90
    }
  }
`
	boundedBucket = `resource "google_storage_bucket" "ops" {
  name                        = "exe-ops"
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  soft_delete_policy {
    retention_duration_seconds = 0
  }
` + deleteRule + "}\n"
)

func storageInputs() Inputs {
	return Inputs{tofuFiles: map[string]any{boundedStack: boundedRepository + "\n" + boundedBucket, "tofu/tailnet/main.tf": "locals {}\n"}}
}

// editStack replaces the first old in the fixture stack.
func editStack(old, new string) func(Inputs) {
	return func(in Inputs) {
		files := in[tofuFiles].(map[string]any)
		text := files[boundedStack].(string)
		if !strings.Contains(text, old) {
			panic("the stack fixture lacks " + old)
		}
		files[boundedStack] = strings.Replace(text, old, new, 1)
	}
}

func TestStorageBoundsOfARepository(t *testing.T) {
	policies := func(blocks string) func(Inputs) { return editStack(keepTagged+keepRecent+deleteOld, blocks) }
	keeps := func(n int) string {
		var out strings.Builder
		for i := range n {
			fmt.Fprintf(&out, "  cleanup_policy {\n    id = \"k%d\"\n    action = \"KEEP\"\n  }\n", i)
		}
		return out.String()
	}
	mixed := strings.Replace(keepTagged, "    condition {", "    most_recent_versions { keep_count = 2 }\n    condition {", 1)
	const dryRun = "  cleanup_policy_dry_run = false\n"
	runCases(t, storageBounds(), storageInputs, []ruleCase{
		{"dry run is not declared", editStack(dryRun, ""), `google_artifact_registry_repository "task" must declare cleanup_policy_dry_run = false`},
		{"dry run is on", editStack(dryRun, "  cleanup_policy_dry_run = true\n"), "cleanup_policy_dry_run = false; it has true"},
		{"dry run is a variable", editStack(dryRun, "  cleanup_policy_dry_run = var.dry_run\n"), "cleanup_policy_dry_run = false; it has var.dry_run"},
		{"nothing deletes", policies(keepTagged), `needs a cleanup policy with action = "DELETE"`},
		{"a floor alone deletes nothing", policies(keepRecent), "most_recent_versions is a floor, not a cap"},
		{"nothing is kept", policies(deleteOld), `needs a cleanup policy with action = "KEEP"`},
		{"no policies want a delete", policies(""), `action = "DELETE"`},
		{"no policies want a keep", policies(""), `action = "KEEP"`},
		{"no cleanup policies", policies(""), "without one it grows without bound"},
		{"KEEP without a version floor", policies(keepBare), "without one it grows without bound"},
		{"tagged KEEP followed by a version floor", policies(keepTagged + keepRecent), "without one it grows without bound"},
		{"both condition shapes in one policy", policies(mixed + deleteOld), `cleanup policy "keep-inuse" has both condition and most_recent_versions`},
		{"past the limit", policies(keeps(10) + deleteOld), "has 11 cleanup policies; Artifact Registry accepts at most 10"},
		{"unknown action", editStack(`"DELETE"`, `"PURGE"`), `cleanup policy "delete-stale" must have action "KEEP" or "DELETE"; it has "PURGE"`},
		{"action from a variable", editStack(`"DELETE"`, "var.action"), `cleanup policy "delete-stale" must have action "KEEP" or "DELETE"; it has var.action`},
		{"action from a template", editStack(`"DELETE"`, `"${var.action}"`), `it has "${var.action}"`},
		{"no action", editStack("    action = \"DELETE\"\n", ""), `cleanup policy "delete-stale" must have action "KEEP" or "DELETE"; it has none`},
		{"a policy without an id", editStack("    id     = \"delete-stale\"\n    action = \"DELETE\"\n", ""), "cleanup policy without an id must have action"},
		{"a policy in a comment does not count", policies(deleteOld + "  # " + strings.ReplaceAll(strings.TrimSpace(keepRecent), "\n", "\n  # ") + "\n"), `action = "KEEP"`},
	})
}

func TestStorageBoundsAcceptsTheseRepositories(t *testing.T) {
	policies := func(blocks string) func(Inputs) { return editStack(keepTagged+keepRecent+deleteOld, blocks) }
	bare := strings.Repeat("  cleanup_policies {\n    action = \"KEEP\"\n  }\n", 9)
	acceptStacks(t, map[string]func(Inputs){
		"a floor with a delete": policies(keepRecent + deleteOld),
		"exactly ten policies":  policies(bare + deleteOld),
		"lower-case actions":    policies(strings.ToLower(keepRecent) + strings.Replace(deleteOld, "DELETE", "delete", 1)),
	})
}

// beside adds a condition to the delete rule of the bucket, which has an age.
func beside(condition string) func(Inputs) {
	return editStack("      age = 30\n", "      age = 30\n      "+condition+"\n")
}

// The bucket of the fixture declares nothing about versioning. varVersioning
// leaves it to a variable, which says no more; versioningOff says it is off.
const (
	varVersioning = "  versioning {\n    enabled = var.keep\n  }\n"
	versioningOff = "  versioning {\n    enabled = false\n  }\n"
)

// stated gives the bucket a versioning block and the delete rule a condition.
func stated(block, condition string) func(Inputs) {
	return func(in Inputs) {
		editStack(deleteRule, block+deleteRule)(in)
		beside(condition)(in)
	}
}

// zeroAge writes an age of 0, which the provider sends only when the flag beside
// it says so.
func zeroAge(flag string) func(Inputs) {
	return editStack("      age = 30\n", "      age = 0\n      send_age_if_zero = "+flag+"\n")
}

// capped writes a generation cap in a versioned bucket, with its own zero flag.
func capped(generations, flag string) func(Inputs) {
	rule := strings.Replace(generationRule, "= 5\n", "= "+generations+"\n      send_num_newer_versions_if_zero = "+flag+"\n", 1)
	return editStack(deleteRule, versioning+rule)
}

func TestStorageBoundsOfABucket(t *testing.T) {
	const (
		access     = "  uniform_bucket_level_access = true\n"
		prevention = "  public_access_prevention    = \"enforced\"\n"
		retention  = "    retention_duration_seconds = 0\n"
		softDelete = "  soft_delete_policy {\n" + retention + "  }\n"
		names      = "\"google_storage_bucket\" \"ops\" {\n  name                        = \"exe-ops\""
	)
	snapshot := func(label, name string) func(Inputs) {
		return editStack(names, fmt.Sprintf("\"google_storage_bucket\" %q {\n  name = %s", label, name))
	}
	runCases(t, storageBounds(), storageInputs, []ruleCase{
		{"an age of the live objects of a versioned bucket", stated(versioning, `with_state = "LIVE"`), "is unbounded"},
		// versioning is Optional and Computed: a bucket with no versioning block
		// keeps the versioning it has, and an imported one can have it on.
		{"an age of the live objects where nothing declares versioning", beside(`with_state = "LIVE"`), "is unbounded"},
		{"an age of the live objects where versioning is a variable", stated(varVersioning, `with_state = "LIVE"`), "is unbounded"},
		{"an age of the live objects where versioning is declared twice", stated(versioningOff+versioningOff, `with_state = "LIVE"`), "is unbounded"},
		{"an age of the archived objects where versioning is off", stated(versioningOff, `with_state = "ARCHIVED"`), "is unbounded"},
		{"turning off versioning leaves old noncurrent objects", stated(versioningOff, `with_state = "LIVE"`), "is unbounded"},
		{"an age of 0 beside a flag from a variable", zeroAge("var.send"), "is unbounded"},
		{"an age from a variable beside the flag for a 0", editStack("      age = 30\n", "      age = var.days\n      send_age_if_zero = true\n"), "is unbounded"},
		{"an age of 0 beside a flag that is off", zeroAge("false"), "is unbounded"},
		{"a generation cap from a variable beside its flag", capped("var.keep", "true"), "is unbounded"},
		{"an age with a noncurrent time and its flag", beside("days_since_noncurrent_time = 5\n      send_days_since_noncurrent_time_if_zero = true"), "is unbounded"},
		{"access is not declared", editStack(access, ""), `google_storage_bucket "ops" must declare uniform_bucket_level_access = true`},
		{"access is off", editStack(access, "  uniform_bucket_level_access = false\n"), "uniform_bucket_level_access = true; it has false"},
		{"access is a variable", editStack(access, "  uniform_bucket_level_access = var.ubla\n"), "uniform_bucket_level_access = true; it has var.ubla"},
		{"prevention is not declared", editStack(prevention, ""), `must declare public_access_prevention = "enforced"`},
		{"prevention is inherited", editStack(prevention, "  public_access_prevention = \"inherited\"\n"), `public_access_prevention = "enforced"; it has "inherited"`},
		{"no soft delete policy", editStack(softDelete, ""), "needs a soft_delete_policy with retention_duration_seconds = 0"},
		{"soft delete without a time", editStack(retention, ""), "must declare soft_delete_policy.retention_duration_seconds = 0"},
		{"soft delete keeps a week", editStack(retention, "    retention_duration_seconds = 604800\n"), "retention_duration_seconds = 0; it has 604800"},
		{"a second soft delete policy", editStack(softDelete, softDelete+strings.Replace(softDelete, "= 0", "= var.days", 1)), "retention_duration_seconds = 0; it has var.days"},
		{"no lifecycle rule", editStack(deleteRule, ""), `google_storage_bucket "ops" is unbounded`},
		{"a storage class bounds nothing", editStack(deleteRule, storageClassRule), "is unbounded"},
		{"a storage class for old generations bounds nothing", editStack(deleteRule, strings.Replace(generationRule, "Delete", "SetStorageClass", 1)), "is unbounded"},
		{"a generation cap without versioning", editStack(deleteRule, generationRule), "is unbounded"},
		{"a generation cap with versioning off", editStack(deleteRule, strings.Replace(versioning, "true", "false", 1)+generationRule), "is unbounded"},
		{"versioning from a variable is not proven", editStack(deleteRule, strings.Replace(versioning, "true", "var.keep", 1)+generationRule), "is unbounded"},
		{"a generation cap from a variable is not proven", editStack(deleteRule, versioning+strings.Replace(generationRule, "= 5", "= var.keep", 1)), "is unbounded"},
		{"an age of a generation without versioning", editStack("      age = 30\n", "      age = 30\n      num_newer_versions = 5\n"), "is unbounded"},
		{"an age from a variable is not proven", editStack("age = 30", "age = var.days"), "is unbounded"},
		{"an age from an expression is not proven", editStack("age = 30", "age = 30 * var.months"), "is unbounded"},
		{"the provider does not send an age of 0", editStack("age = 30", "age = 0"), "is unbounded"},
		{"objects after a date stay", editStack("age = 30", `created_before = "2026-01-01"`), "is unbounded"},
		{"objects without the prefix stay", editStack("age = 30", `matches_prefix = ["tmp/"]`), "is unbounded"},
		{"an age of a storage class rule beside a delete", editStack(deleteRule, generationRule+storageClassRule), "is unbounded"},
		{"a delete from a variable is not proven", editStack(`"Delete"`, "var.action"), "is unbounded"},
		{"any state without an age", editStack("age = 30", `with_state = "ANY"`), "is unbounded"},
		{"an age of the archived objects only", beside(`with_state = "ARCHIVED"`), "no condition beside it that can leave an object out"},
		{"an age of a state from a variable", beside("with_state = var.state"), "is unbounded"},
		{"an age below a prefix", beside(`matches_prefix = ["tmp/"]`), "is unbounded"},
		{"an age of a suffix", beside(`matches_suffix = [".log"]`), "is unbounded"},
		{"an age of a storage class", beside(`matches_storage_class = ["NEARLINE"]`), "is unbounded"},
		{"an age of the large objects", beside("size_above_bytes = 1024"), "is unbounded"},
		{"an age of the small objects", beside("size_below_bytes = 1024"), "is unbounded"},
		{"an age before a date", beside(`created_before = "2026-01-01"`), "is unbounded"},
		{"an age with a custom time", beside("days_since_custom_time = 1"), "is unbounded"},
		{"an age of a noncurrent object", beside("send_days_since_noncurrent_time_if_zero = true"), "is unbounded"},
		{"an age of an object with a custom time", beside("send_days_since_custom_time_if_zero = true"), "is unbounded"},
		{"an age with a generation cap of 0", beside("send_num_newer_versions_if_zero = true"), "is unbounded"},
		{"an age beside a flag from a variable", beside("send_days_since_noncurrent_time_if_zero = var.send"), "is unbounded"},
		{"an age beside a flag that nobody knows", beside("send_mood_if_zero = false"), "is unbounded"},
		{"an age beside a condition that nobody knows", beside("matches_mood = true"), "is unbounded"},
		{"an age beside a block that nobody knows", beside("contexts {\n        key = \"x\"\n      }"), "is unbounded"},
		{"a generation cap below a prefix", editStack(deleteRule, versioning+strings.Replace(generationRule, "= 5\n", "= 5\n      matches_prefix = [\"tmp/\"]\n", 1)), "is unbounded"},
		{"a generation cap limited by age", editStack(deleteRule, versioning+strings.Replace(generationRule, "= 5\n", "= 5\n      age = 30\n", 1)), "is unbounded"},
		{"a generation cap beside an age from a variable", editStack(deleteRule, versioning+strings.Replace(generationRule, "= 5\n", "= 5\n      age = var.days\n", 1)), "is unbounded"},
		{"snapshots by label", snapshot("exe_SNAPSHOTS", `"exe-ops"`), "is a snapshot bucket, so it must have no delete lifecycle rule"},
		{"snapshots by name", snapshot("ops", `"${var.prefix}-Snapshot-store"`), "is a snapshot bucket"},
		{"a snapshot bucket is also checked", func(in Inputs) { snapshot("snapshots", `"x"`)(in); editStack(access, "")(in) }, "uniform_bucket_level_access"},
	})
}

// A rule whose condition leaves objects out is no bound of the bucket by
// itself; one rule beside it that reaches every object is. One test says both,
// so neither half can pass alone (#909).
func TestStorageBoundsTakesANarrowRuleOnlyBesideAWideOne(t *testing.T) {
	narrow := storageInputs()
	editStack(deleteRule, prefixRule())(narrow)
	got := findingsOf(t, storageBounds(), narrow)
	if len(got) != 1 || !strings.Contains(got[0].Message, "is unbounded") {
		t.Fatalf("a bucket whose only rule holds to one prefix: findings = %v, want it unbounded", got)
	}
	for name, rules := range map[string]string{
		"the wide rule first": deleteRule + prefixRule(),
		"the wide rule last":  prefixRule() + deleteRule,
	} {
		t.Run(name, func(t *testing.T) {
			in := storageInputs()
			editStack(deleteRule, rules)(in)
			if got := findingsOf(t, storageBounds(), in); len(got) != 0 {
				t.Errorf("findings = %v, want none", got)
			}
		})
	}
}

// prefixRule deletes under one prefix alone, so it leaves the rest of the
// bucket behind.
func prefixRule() string {
	return strings.Replace(deleteRule, "age = 30\n", "age = 1\n      matches_prefix = [\"tmp/\"]\n", 1)
}

func TestStorageBoundsAcceptsTheseBuckets(t *testing.T) {
	acceptStacks(t, map[string]func(Inputs){
		"a generation cap":              editStack(deleteRule, versioning+generationRule),
		"an age in a versioned bucket":  editStack(deleteRule, versioning+deleteRule),
		"an age before a narrower rule": editStack(deleteRule, deleteRule+generationRule),
		"an age of any state":           beside(`with_state = "ANY"`),
		"an age with a flag for a 0":    beside("send_age_if_zero = true"),
		// An age of 0 is met the moment an object is written, and the flag is
		// what makes the provider send the 0 at all.
		"an age of 0 the provider sends":    zeroAge("true"),
		"a generation cap beside its flag":  capped("5", "true"),
		"a generation cap, its flag is off": capped("5", "false"),
		"an age, its flag off":              beside("send_age_if_zero = false"),
		"an age, noncurrent flag off":       beside("send_days_since_noncurrent_time_if_zero = false"),
		"an age, custom time flag off":      beside("send_days_since_custom_time_if_zero = false"),
		"an age, generation flag off":       beside("send_num_newer_versions_if_zero = false"),
		"a lower-case delete":               editStack(`"Delete"`, `"delete"`),
		"a snapshot bucket without a delete": func(in Inputs) {
			editStack(`"google_storage_bucket" "ops"`, `"google_storage_bucket" "snapshots"`)(in)
			editStack(deleteRule, "")(in)
		},
		"braces in a string":               editStack("  name                        = \"exe-ops\"\n", "  name = \"exe-ops\"\n  labels = { note = \"unbalanced { brace\" }\n"),
		"braces in a comment":              editStack("  name                        = \"exe-ops\"\n", "  # a stray } lives here\n  name = \"exe-ops\"\n"),
		"another resource type":            editStack(`"google_storage_bucket" "ops"`, `"google_storage_bucket_object" "ops"`),
		"data source with lifecycle rules": editStack(`resource "google_storage_bucket" "ops"`, `data "google_storage_bucket" "ops"`),
		"a data source is not a sink":      editStack(boundedBucket, "data \"google_storage_bucket\" \"ops\" {\n  name = \"exe-ops\"\n}\n"),
		"no files":                         func(in Inputs) { in[tofuFiles] = map[string]any{} },
	})
}

func TestHCLStringRequiresBothQuotes(t *testing.T) {
	for _, raw := range []string{`"KEEP`, `KEEP"`} {
		if value, ok := hclString(raw); ok || value != "" {
			t.Errorf("hclString(%q) = (%q, %t), want no literal", raw, value, ok)
		}
	}
}

func acceptStacks(t *testing.T, cases map[string]func(Inputs)) {
	t.Helper()
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			in := storageInputs()
			change(in)
			if got := findingsOf(t, storageBounds(), in); len(got) != 0 {
				t.Errorf("findings = %v, want none", got)
			}
		})
	}
}

func TestStorageBoundsReportsAFileItCannotRead(t *testing.T) {
	for _, c := range []struct{ name, text, want string }{
		{"not UTF-8", boundedBucket + "# \xff\xfe\n", "cannot check its storage sinks: the file is not UTF-8"},
		{"not HCL", "resource \"google_storage_bucket\" \"b\" {\n", "cannot check its storage sinks: line 1: the block resource is not closed"},
		{"missing closing quote", "action = \"KEEP\n", "cannot check its storage sinks: line 1: the string is not closed"},
		{"missing opening quote", "action = KEEP\"\n", "cannot check its storage sinks: line 1: the string is not closed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := findingsOf(t, storageBounds(), Inputs{tofuFiles: map[string]any{boundedStack: c.text}})
			if len(got) != 1 || got[0].Path != boundedStack || got[0].Message != c.want {
				t.Errorf("findings = %v, want %q for %s", got, c.want, boundedStack)
			}
		})
	}
}

func TestStorageBoundsReadsFilesInOrderAndNamesEach(t *testing.T) {
	open := strings.Replace(boundedBucket, deleteRule, "", 1)
	got := findingsOf(t, storageBounds(), Inputs{tofuFiles: map[string]any{"tofu/b/main.tf": open, "tofu/a/modules/x/main.tf": open}})
	if len(got) != 2 || got[0].Path != "tofu/a/modules/x/main.tf" || got[1].Path != "tofu/b/main.tf" {
		t.Errorf("findings = %v, want one for each file, in path order", got)
	}
}
