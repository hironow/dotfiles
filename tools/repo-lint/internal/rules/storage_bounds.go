package rules

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/hironow/dotfiles/tools/repo-lint/internal/hclblocks"
)

const tofuFiles = "tofu/**/*.tf"

// storageBounds: a sink without a bound fails nothing and alerts nobody; it
// only costs a little more each month. The rule judges literals. It reports a
// value it cannot evaluate, and it does not follow remote modules or dynamic
// blocks.
func storageBounds() Rule {
	const id = "storage-bounds"
	return Rule{
		ID:     id,
		Why:    "every Artifact Registry repository and GCS bucket in OpenTofu declares how it stops growing (gcp-cost-guardrails)",
		Inputs: []Input{{Path: tofuFiles, Format: Text, Glob: true}},
		check: func(in Inputs) []Finding {
			files, _ := in[tofuFiles].(map[string]any)
			var out []Finding
			for _, path := range slices.Sorted(maps.Keys(files)) {
				r := &report{rule: id, path: path}
				text, _ := files[path].(string)
				checkStorageSinks(r, text)
				out = append(out, r.out...)
			}
			return out
		},
	}
}

func checkStorageSinks(r *report, text string) {
	if !utf8.ValidString(text) {
		r.add("cannot check its storage sinks: the file is not UTF-8")
		return
	}
	file, err := hclblocks.Parse(text)
	if err != nil {
		r.add("cannot check its storage sinks: %v", err)
		return
	}
	for _, block := range file.Blocks {
		if block.Kind != "resource" || len(block.Labels) != 2 {
			continue
		}
		s := sink{report: r, where: fmt.Sprintf("%s %q", block.Labels[0], block.Labels[1]), label: block.Labels[1], body: block.Body}
		switch block.Labels[0] {
		case "google_artifact_registry_repository":
			s.checkRepository()
		case "google_storage_bucket":
			s.checkBucket()
		}
	}
}

// sink is one resource that stores billed data.
type sink struct {
	report *report
	where  string
	label  string
	body   hclblocks.Body
}

func (s sink) add(format string, args ...any) {
	s.report.add("%s %s", s.where, fmt.Sprintf(format, args...))
}

// requireLiteral reports an attribute that is absent, or that is not written
// as exactly the literal. name is the attribute as the reader looks for it.
func (s sink) requireLiteral(body hclblocks.Body, key, name, want, reason string) {
	switch got, ok := body.Attributes[key]; {
	case !ok:
		s.add("must declare %s = %s: %s", name, want, reason)
	case got != want:
		s.add("must declare %s = %s; it has %s: %s", name, want, got, reason)
	}
}

// checkRepository holds the traps of cleanup policies: KEEP beats DELETE, a
// most_recent_versions policy only promises not to delete, and the API rejects
// some shapes that a plan accepts.
func (s sink) checkRepository() {
	const maxPolicies = 10
	s.requireLiteral(s.body, "cleanup_policy_dry_run", "cleanup_policy_dry_run", "false", "a dry run leaves every cleanup policy inert")
	// The provider spells the block cleanup_policies; the prose, cleanup_policy.
	policies := s.body.Children("cleanup_policies", "cleanup_policy")
	if len(policies) > maxPolicies {
		s.add("has %d cleanup policies; Artifact Registry accepts at most %d, and only the apply fails", len(policies), maxPolicies)
	}
	keeps, deletes, onlyFloors := 0, 0, true
	for _, policy := range policies {
		condition := len(policy.Children("condition")) > 0
		recent := len(policy.Children("most_recent_versions")) > 0
		if condition && recent {
			s.add("%s has both condition and most_recent_versions; Artifact Registry accepts one of them, and only the apply fails", policyName(policy))
		}
		action, _ := hclString(policy.Attributes["action"])
		switch strings.ToUpper(action) {
		case "KEEP":
			keeps++
			onlyFloors = onlyFloors && recent && !condition
		case "DELETE":
			deletes++
		default:
			got := policy.Attributes["action"]
			if got == "" {
				got = "none"
			}
			s.add(`%s must have action "KEEP" or "DELETE"; it has %s`, policyName(policy), got)
		}
	}
	switch {
	case deletes > 0:
	case keeps > 0 && onlyFloors:
		s.add(`needs a cleanup policy with action = "DELETE": most_recent_versions is a floor, not a cap, so nothing is ever deleted`)
	default:
		s.add(`needs a cleanup policy with action = "DELETE": without one it grows without bound`)
	}
	if keeps == 0 {
		s.add(`needs a cleanup policy with action = "KEEP": only a KEEP protects the image a running workload pulls`)
	}
}

func policyName(policy hclblocks.Body) string {
	if id, ok := hclString(policy.Attributes["id"]); ok {
		return fmt.Sprintf("cleanup policy %q", id)
	}
	return "cleanup policy without an id"
}

func (s sink) checkBucket() {
	s.requireLiteral(s.body, "uniform_bucket_level_access", "uniform_bucket_level_access", "true", "object ACLs hide who can read the bucket")
	s.requireLiteral(s.body, "public_access_prevention", "public_access_prevention", `"enforced"`, "the default is inherited, not declared here")
	softDeletes := s.body.Children("soft_delete_policy")
	if len(softDeletes) == 0 {
		s.add("needs a soft_delete_policy with retention_duration_seconds = 0: the default bills every deleted object for 7 more days")
	}
	for _, policy := range softDeletes {
		s.requireLiteral(policy, "retention_duration_seconds", "soft_delete_policy.retention_duration_seconds", "0", "any other value bills deleted objects")
	}
	versioned := slices.ContainsFunc(s.body.Children("versioning"), func(v hclblocks.Body) bool { return v.Attributes["enabled"] == "true" })
	deletes, bounded := false, false
	for _, rule := range s.body.Children("lifecycle_rule") {
		for _, action := range rule.Children("action") {
			if kind, _ := hclString(action.Attributes["type"]); strings.EqualFold(kind, "Delete") {
				deletes = true
				bounded = bounded || slices.ContainsFunc(rule.Children("condition"), func(c hclblocks.Body) bool { return isMetInTime(c, versioned) })
			}
		}
	}
	switch snapshots := s.holdsSnapshots(); {
	case snapshots && deletes:
		s.add("is a snapshot bucket, so it must have no delete lifecycle rule: a rule cannot tell a referenced snapshot from an abandoned one, and deleting a referenced one makes a suspended task impossible to resume")
	case !snapshots && !bounded:
		s.add("is unbounded: it needs a lifecycle_rule whose action is Delete, with a literal age, or with a literal num_newer_versions and versioning enabled = true")
	}
}

// isMetInTime reports whether what the bucket piles up comes to meet a
// lifecycle condition. Of all conditions of Cloud Storage only the age does so
// for every object. num_newer_versions never matches a live object, so it needs
// versioning, also beside an age. The provider does not send a 0.
func isMetInTime(condition hclblocks.Body, versioned bool) bool {
	positive := regexp.MustCompile(`^[1-9][0-9]*$`)
	if generations, ok := condition.Attributes["num_newer_versions"]; ok {
		return versioned && positive.MatchString(generations)
	}
	return positive.MatchString(condition.Attributes["age"])
}

// holdsSnapshots reads the name as written, so "${var.prefix}-snapshots" counts.
func (s sink) holdsSnapshots() bool {
	return strings.Contains(strings.ToLower(s.label+" "+s.body.Attributes["name"]), "snapshot")
}

// hclString is the value of a plain quoted string. An expression, a template
// included, has a value only OpenTofu knows.
func hclString(raw string) (string, bool) {
	inner, opened := strings.CutPrefix(raw, `"`)
	inner, closed := strings.CutSuffix(inner, `"`)
	if !opened || !closed || strings.ContainsAny(inner, `"\`) || strings.Contains(inner, "${") || strings.Contains(inner, "%{") {
		return "", false
	}
	return inner, true
}
