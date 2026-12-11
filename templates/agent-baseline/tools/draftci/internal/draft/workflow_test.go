package draft

import (
	"encoding/base64"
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
