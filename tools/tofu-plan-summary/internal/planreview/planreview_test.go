package planreview

import (
	"slices"
	"strings"
	"testing"
)

func change(address string, actions ...string) Change {
	parts := strings.Split(address, ".")
	name, _, _ := strings.Cut(parts[1], "[")
	return Change{Address: address, Type: parts[0], Name: name, Actions: actions}
}

func list(t *testing.T, planned ...Change) []Change {
	t.Helper()
	changes, err := List(planned)
	if err != nil {
		t.Fatal(err)
	}
	return changes
}

func TestSummaryGroupsTheChangesByActionAndType(t *testing.T) {
	changes := list(t,
		change("google_storage_bucket.ops", "create"),
		change("google_storage_bucket.build", "create"),
		change("google_storage_bucket.kept", "no-op"),
		change("google_compute_network.exe", "update"),
		change("google_service_account.node", "delete", "create"),
		change("tailscale_acl.this", "forget"),
	)
	want := `plan summary: 5 resource change(s) [2 '+', 1 '-/+', 1 '.', 1 '~']
(addresses only -- no attribute values are printed, deliberately)

    ~  google_compute_network.exe
  -/+  google_service_account.node
    +  google_storage_bucket.build
    +  google_storage_bucket.ops
    .  tailscale_acl.this

by resource type:
    1  google_compute_network
    1  google_service_account
    2  google_storage_bucket
    1  tailscale_acl
`
	if got := Summary(changes); got != want {
		t.Errorf("summary:\n%s\nwant:\n%s", got, want)
	}
}

func TestSummaryOfAPlanThatChangesNothing(t *testing.T) {
	got := Summary(list(t, change("a.b", "no-op")))
	if !strings.HasPrefix(got, "plan summary: 0 resource change(s) []\n") {
		t.Errorf("summary = %q", got)
	}
}

func TestSummaryMarksEveryAction(t *testing.T) {
	for _, c := range []struct {
		actions []string
		want    string
	}{
		{[]string{"create"}, "    +  a.b\n"},
		{[]string{"delete"}, "    -  a.b\n"},
		{[]string{"update"}, "    ~  a.b\n"},
		{[]string{"delete", "create"}, "  -/+  a.b\n"},
		{[]string{"create", "delete"}, "  +/-  a.b\n"},
		{[]string{"read"}, "    <  a.b\n"},
		{[]string{"forget"}, "    .  a.b\n"},
		{[]string{"create", "forget"}, "  create/forget  a.b\n"},
		{[]string{"no-op", "read"}, "  no-op/read  a.b\n"},
	} {
		if got := Summary(list(t, change("a.b", c.actions...))); !strings.Contains(got, c.want) {
			t.Errorf("%v: summary = %q, want the line %q", c.actions, got, c.want)
		}
	}
}

func TestListRefusesAChangeItCannotShow(t *testing.T) {
	whole := change("a.b", "create")
	for name, broken := range map[string]Change{
		"address": {Type: "a", Name: "b", Actions: []string{"create"}},
		"type":    {Address: "a.b", Name: "b", Actions: []string{"create"}},
		"name":    {Address: "a.b", Type: "a", Actions: []string{"create"}},
		"actions": {Address: "a.b", Type: "a", Name: "b"},
	} {
		_, err := List([]Change{whole, broken})
		if err == nil || !strings.Contains(err.Error(), "resource change 2 has no "+name) {
			t.Errorf("no %s: error = %v", name, err)
		}
	}
}

func TestListOrdersTheObjectsOfOneAddressByAction(t *testing.T) {
	for _, planned := range [][]Change{
		{change("a.b", "update"), change("a.b", "delete")},
		{change("a.b", "delete"), change("a.b", "update")},
	} {
		if got := Summary(list(t, planned...)); !strings.Contains(got, "    -  a.b\n    ~  a.b\n") {
			t.Errorf("summary = %q", got)
		}
	}
}

func TestListLeavesItsInputAlone(t *testing.T) {
	planned := []Change{change("b.b", "create"), change("a.a", "create")}
	list(t, planned...)
	if planned[0].Address != "b.b" {
		t.Error("List sorted the caller's slice")
	}
}

func TestCreatesOnlyRefusesToTouchWhatExists(t *testing.T) {
	for _, c := range []struct {
		actions []string
		want    string
	}{
		{[]string{"create"}, ""},
		{[]string{"read"}, ""},
		{[]string{"update"}, "    ~ a.b"},
		{[]string{"delete"}, "    - a.b"},
		{[]string{"delete", "create"}, "    -/+ a.b"},
		{[]string{"create", "delete"}, "    +/- a.b"},
		{[]string{"forget"}, "    . a.b"},
	} {
		changes := list(t, change("a.b", c.actions...), change("c.d", "create"))
		if got := (Requirements{}).Violations(changes); len(got) != 0 {
			t.Errorf("%v without a requirement: %q", c.actions, got)
		}
		got := Requirements{CreatesOnly: true}.Violations(changes)
		if c.want == "" {
			if len(got) != 0 {
				t.Errorf("%v: %q, want no violation", c.actions, got)
			}
			continue
		}
		if len(got) != 1 || !strings.HasPrefix(got[0], "plan is not create-only") || !strings.HasSuffix(got[0], ":\n"+c.want) {
			t.Errorf("%v: %q, want only %q listed", c.actions, got, c.want)
		}
	}
}

func TestPrefixesHoldEveryResourceName(t *testing.T) {
	changes := list(t,
		change("google_storage_bucket.snapshots", "create"),
		change(`google_project_service.enabled["compute.googleapis.com"]`, "create"),
	)
	for _, c := range []struct {
		prefixes []string
		foreign  []string
	}{
		{nil, nil},
		{[]string{"snap", "enabled"}, nil},
		{[]string{"snapshots"}, []string{`google_project_service.enabled["compute.googleapis.com"]`}},
		{[]string{"google", "compute"}, []string{`google_project_service.enabled["compute.googleapis.com"]`, "google_storage_bucket.snapshots"}},
	} {
		got := Requirements{Prefixes: c.prefixes}.Violations(changes)
		if len(c.foreign) == 0 {
			if len(got) != 0 {
				t.Errorf("%q: %q, want no violation", c.prefixes, got)
			}
			continue
		}
		if len(got) != 1 || !strings.HasSuffix(got[0], ":\n    "+strings.Join(c.foreign, "\n    ")) {
			t.Errorf("%q: %q, want %q", c.prefixes, got, c.foreign)
		}
	}
}

func reviewed(text string) Requirements {
	return Requirements{Reviewed: &ReviewedList{Source: "expected.txt", Text: text}}
}

func TestReviewedListHoldsThePlanInBothDirections(t *testing.T) {
	changes := list(t,
		change("google_cloud_run_v2_job.l2", "create"),
		change("google_container_cluster.exe", "update"),
		change(`google_project_service.enabled["run.googleapis.com"]`, "create"),
	)
	const whole = `# Reviewed.

   # indented
+ google_cloud_run_v2_job.l2
	~   google_container_cluster.exe
+ google_project_service.enabled["run.googleapis.com"]
`
	const (
		unlisted = "change(s) the plan makes that expected.txt does not list:"
		absent   = "change(s) expected.txt lists that the plan does NOT make -- something that was reviewed is not going to happen:"
	)
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"exact", whole, nil},
		{"CRLF line ends", strings.ReplaceAll(whole, "\n", "\r\n"), nil},
		{"a change nobody reviewed", strings.Replace(whole, "+ google_cloud_run_v2_job.l2", "", 1), []string{unlisted + "\n    + google_cloud_run_v2_job.l2"}},
		{"a reviewed change is absent", whole + "- b.gone\n+ b.gone\n- a.gone\n- a.gone\n", []string{absent + "\n    - a.gone\n    + b.gone\n    - b.gone"}},
		{"another action", strings.Replace(whole, "~ ", "-/+ ", 1), []string{unlisted + "\n    ~ google_container_cluster.exe", absent + "\n    -/+ google_container_cluster.exe"}},
		{"empty", "", []string{unlisted + "\n    + google_cloud_run_v2_job.l2\n    ~ google_container_cluster.exe\n    + google_project_service.enabled[\"run.googleapis.com\"]"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := reviewed(c.text).Violations(changes); !slices.Equal(got, c.want) {
				t.Errorf("violations = %q, want %q", got, c.want)
			}
		})
	}
}

func TestReviewedListNamesTheLineItCannotRead(t *testing.T) {
	for _, c := range []struct{ line, want string }{
		{"a.b", `expected.txt line 2: expected '<action> <address>', got "a.b"`},
		{"~", `expected.txt line 2: expected '<action> <address>', got "~"`},
		{"~ a.b extra", `expected.txt line 2: expected '<action> <address>', got "~ a.b extra"`},
		{"? a.b", `expected.txt line 2: "?" is not an action. Use one of + +/- - -/+ . < ~`},
		{"no-op a.b", `expected.txt line 2: "no-op" is not an action`},
	} {
		got := reviewed("# header\n" + c.line + "\n+ c.d\n").Violations(list(t, change("a.b", "update")))
		if len(got) != 1 || !strings.HasPrefix(got[0], c.want) {
			t.Errorf("%q: %q, want one starting with %q", c.line, got, c.want)
		}
	}
}

func TestAnUnreadableReviewedListIsAViolation(t *testing.T) {
	need := Requirements{Reviewed: &ReviewedList{Source: "x.txt", Unreadable: "open x.txt: no such file"}}
	if got := need.Violations(nil); !slices.Equal(got, []string{"--expect-changes: open x.txt: no such file"}) {
		t.Errorf("violations = %q", got)
	}
}

func TestEveryPrintedMarkerCanBeReviewed(t *testing.T) {
	for _, actions := range [][]string{{"create"}, {"delete"}, {"update"}, {"delete", "create"}, {"create", "delete"}, {"read"}, {"forget"}} {
		changes := list(t, change("a.b", actions...))
		if got := reviewed(marker(actions) + " a.b").Violations(changes); len(got) != 0 {
			t.Errorf("%v: %q", actions, got)
		}
	}
}

func TestViolationsKeepTheirOrder(t *testing.T) {
	need := reviewed("")
	need.CreatesOnly, need.Prefixes = true, []string{"x"}
	got := need.Violations(list(t, change("a.b", "update")))
	if len(got) != 3 || !strings.HasPrefix(got[0], "plan is not") || !strings.HasPrefix(got[1], "resource name(s)") || !strings.HasPrefix(got[2], "change(s) the plan makes") {
		t.Errorf("violations = %q", got)
	}
}
