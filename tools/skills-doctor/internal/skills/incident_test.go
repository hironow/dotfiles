package skills

import (
	"strings"
	"testing"
	"time"
)

const validIncident = `{"id":"x-1","title":"t","source":"https://example.com/a","reviewedAt":"2026-12-22","reviewAfter":"2027-01-05",
"advice":"a","files":[],"prefixes":[],"markers":["LONG_MARKER"],"together":[],"paths":[],"hosts":[],"repositories":["a/b"]}`

func TestParseIncident(t *testing.T) {
	for name, tc := range map[string]struct {
		old, new string
		ok       bool
	}{
		"valid":                                    {"", "", true},
		"an unknown member":                        {`"id"`, `"extra":1,"id"`, false},
		"a bad id":                                 {"x-1", "X 1", false},
		"a source that is not https":               {"https://example.com/a", "http://example.com/a", false},
		"no advice":                                {`"advice":"a"`, `"advice":""`, false},
		"a review date that is wrong":              {"2026-12-22", "2026-13-22", false},
		"an expiry before the review":              {"2027-01-05", "2026-12-01", false},
		"a hash that is not SHA-256":               {`"files":[]`, `"files":[{"sha256":"abc","label":"l"}]`, false},
		"a prefix without a length":                {`"prefixes":[]`, `"prefixes":[{"bytes":0,"sha256":"` + strings.Repeat("a", 64) + `","label":"l"}]`, false},
		"a marker short enough to match by chance": {"LONG_MARKER", "abc", false},
		"one string is not a combination":          {`"together":[]`, `"together":[["inflateRawSync"]]`, false},
		"an absolute path":                         {`"paths":[]`, `"paths":["/etc"]`, false},
		"a host in upper case":                     {`"hosts":[]`, `"hosts":["A.example.com"]`, false},
		"a repository without an owner":            {"a/b", "b", false},
		"no indicator at all":                      {`"markers":["LONG_MARKER"],"together":[],"paths":[],"hosts":[],"repositories":["a/b"]`, `"markers":[],"together":[],"paths":[],"hosts":[],"repositories":[]`, false},
	} {
		t.Run(name, func(t *testing.T) {
			text := strings.Replace(validIncident, tc.old, tc.new, 1)
			if tc.old != "" && text == validIncident {
				t.Fatal("the case changed nothing")
			}
			_, err := ParseIncident([]byte(text))
			if (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok=%v", err, tc.ok)
			}
		})
	}
}

func TestOverdue(t *testing.T) {
	i := Incident{ReviewAfter: "2027-01-05"}
	if i.Overdue(time.Date(2027, 1, 5, 23, 0, 0, 0, time.UTC)) {
		t.Error("overdue on its last day")
	}
	if !i.Overdue(time.Date(2027, 1, 6, 0, 0, 0, 0, time.UTC)) {
		t.Error("not overdue on the day after")
	}
}
