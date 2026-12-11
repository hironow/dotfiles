package draft

import (
	"encoding/base64"
	"regexp"
	"strings"
	"testing"
)

func TestProjection(t *testing.T) {
	job := func(name, condition, needs string) string {
		return "job\t" + name + "\t" + base64.StdEncoding.EncodeToString([]byte(condition)) + "\t" + needs + "\t0\n"
	}
	const event = "event\tpull_request\ntype\tready_for_review\n"
	parent := job("parent", "github.event.pull_request.draft == false", "")
	for _, tc := range []struct{ s, issue string }{
		{event + parent + job("child", "", "parent"), ""},
		{event + parent + job("child", "always()", "parent"), "child"},
		{event + parent + job("child", "contains('always()', 'x')", "parent"), ""},
		{event + job("parent", "(github.event.pull_request.draft == false) || true", ""), "parent"},
		{event + job("a", "", "b") + job("b", "", "a"), "a, b"},
		{"event\tpull_request\n" + parent, "ready_for_review"},
		{"event\tpush\n" + job("child", "always()", ""), ""},
		{"job\ta\t_\t\t0", "base64"},
		{"", "missing workflow event"},
	} {
		err := CheckProjection(tc.s)
		if tc.issue == "" && err != nil || tc.issue != "" && (err == nil || !strings.Contains(err.Error(), tc.issue)) {
			t.Errorf("check %q: %v; want %q", tc.s, err, tc.issue)
		}
	}
}

func TestSplitAtSplitsOnlyTopLevelUnquotedOperators(t *testing.T) {
	if a, b, ok := splitAt("a || b", "||"); !ok || a != "a " || b != " b" {
		t.Errorf("plain: %q %q %t", a, b, ok)
	}
	if _, _, ok := splitAt("a && b", "||"); ok {
		t.Error("a missing operator does not split")
	}
	if a, _, ok := splitAt("'||' || b", "||"); !ok || a != "'||' " {
		t.Errorf("quoted: %q %t", a, ok)
	}
	if a, _, ok := splitAt("'a''b' || c", "||"); !ok || a != "'a''b' " {
		t.Errorf("escaped quote: %q %t", a, ok)
	}
	if a, _, ok := splitAt("f(a) || b", "||"); !ok || a != "f(a) " {
		t.Errorf("call: %q %t", a, ok)
	}
	if a, _, ok := splitAt("x[0] || b", "||"); !ok || a != "x[0] " {
		t.Errorf("subscript: %q %t", a, ok)
	}
	if _, _, ok := splitAt("(a || b", "||"); ok {
		t.Error("an unbalanced prefix does not split")
	}
	if _, _, ok := splitAt("'a'", "||"); ok {
		t.Error("a trailing quote alone does not split")
	}
}

func TestBalancedParentheses(t *testing.T) {
	for _, tc := range []struct {
		s    string
		want bool
	}{
		{"", true},
		{"()", true},
		{"(a)", true},
		{"'a'", true},
		{"(", false},
		{"(a", false},
		{"(()", false},
		{")(", false},
		{"'", false},
	} {
		if got := balanced(tc.s); got != tc.want {
			t.Errorf("balanced(%q) = %t, want %t", tc.s, got, tc.want)
		}
	}
}

func TestFalseOnDraftComposesPredicates(t *testing.T) {
	atom := regexp.MustCompile(falseAtom)
	truthy := "github.event.pull_request.draft == false"
	for _, tc := range []struct {
		s    string
		want bool
	}{
		{truthy, true},
		{"!github.event.pull_request.draft", true},
		{"github.event_name != 'pull_request'", true},
		{"false", true},
		{"true", false},
		{truthy + " || true", false},
		{truthy + " || false", true},
		{truthy + " && true", true},
		{truthy + " && false", true},
		{"(" + truthy + ")", true},
		{"(falseX", false},
		{"false)", false},
		{"(" + truthy + ") == (" + truthy + ")", false},
	} {
		if got := falseOnDraft(tc.s, atom); got != tc.want {
			t.Errorf("falseOnDraft(%q) = %t, want %t", tc.s, got, tc.want)
		}
	}
}

func TestProjectionShapesAndExceptions(t *testing.T) {
	job := func(name, condition, needs string) string {
		return "job\t" + name + "\t" + base64.StdEncoding.EncodeToString([]byte(condition)) + "\t" + needs + "\t0\n"
	}
	draft := "github.event.pull_request.draft == false"
	for _, tc := range []struct{ s, issue string }{
		{"event\tnull\n", "missing workflow event"},
		{"event\t\n", "missing workflow event"},
		{"event\tpull_request\ntype\ta\tb\n", "invalid workflow projection"},
		{"job\tx\n", "invalid workflow projection"},
		{"a\tb\tc\td\te\n", "invalid workflow projection"},
		{"event\tpull_request\ntype\tlabeled\n" + job("cql", "always()", ""), "ready_for_review"},
		{"event\tpull_request\ntype\tready_for_review\n" + job("j", "${{ "+draft, ""), "draft skip not established"},
		{"event\tpull_request\ntype\tready_for_review\n" + job("j", draft+" }}", ""), "draft skip not established"},
		{"event\tpull_request\ntype\tready_for_review\n" + job("j", "${{falseXY", ""), "draft skip not established"},
		{"event\tpull_request\ntype\tready_for_review\n" + job("j", "XYZfalse}}", ""), "draft skip not established"},
	} {
		err := CheckProjection(tc.s)
		if tc.issue == "" && err != nil || tc.issue != "" && (err == nil || !strings.Contains(err.Error(), tc.issue)) {
			t.Errorf("check %q: %v; want %q", tc.s, err, tc.issue)
		}
	}
}
