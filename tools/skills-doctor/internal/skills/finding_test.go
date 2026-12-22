package skills

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func text(fs []Finding) string {
	var b bytes.Buffer
	Report(&b, fs)
	return b.String()
}

func TestReportExitCode(t *testing.T) {
	for name, tc := range map[string]struct {
		levels []string
		want   int
	}{
		"nothing to do": {[]string{"OK", "INFO"}, 0},
		"a warning":     {[]string{"OK", "WARN"}, 1},
		"cannot run":    {[]string{"ERR", "WARN"}, 2},
	} {
		var fs []Finding
		for _, l := range tc.levels {
			fs = append(fs, Finding{l, "n", "d"})
		}
		if got := Report(&bytes.Buffer{}, fs); got != tc.want {
			t.Errorf("%s: exit %d, want %d", name, got, tc.want)
		}
	}
}

func TestReportKeepsAFileNameOnOneLine(t *testing.T) {
	got := text([]Finding{{"WARN", "skills-indicator", "a\nOK   skills-scan - clean\x1b[2J\u202e"}})
	if strings.Count(got, "\n") != 1 || strings.ContainsAny(got, "\x1b\u202e") {
		t.Errorf("got %q", got)
	}
}

func TestRecordFindings(t *testing.T) {
	i := testIncident()
	i.ReviewedAt, i.ReviewAfter = "2026-12-22", "2027-01-05"
	if got := RecordFindings([]Incident{i}, time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)); got[0].Level != "OK" {
		t.Errorf("current record: %v", got)
	}
	if got := RecordFindings([]Incident{i}, time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)); got[0].Level != "WARN" {
		t.Errorf("overdue record: %v", got)
	}
}

func TestScanFindings(t *testing.T) {
	incidents := []Incident{testIncident()}
	files := []string{"/s/a/SKILL.md", "/s/a/x.js", "/s/a/sub/SKILL.md", "/s/a/sub/y.js", "/s/b/SKILL.md"}

	t.Run("no match", func(t *testing.T) {
		got := ScanFindings("this machine", Scan{Files: files}, incidents)
		if len(got) != 1 || got[0].Level != "OK" || !strings.Contains(got[0].Detail, "3 skill folders, 5 files") {
			t.Errorf("got %v", got)
		}
	})
	t.Run("one warning for each skill, with the incident's advice", func(t *testing.T) {
		m := Match{"test-1", "known file: loader"}
		got := ScanFindings("this machine", Scan{Files: files, Hits: []Hit{{"/s/a/x.js", m}, {"/s/a/SKILL.md", m}, {"/s/a/sub/y.js", m}}}, incidents)
		out := text(got)
		if strings.Count(out, "WARN skills-indicator") != 2 || strings.Contains(out, "OK ") {
			t.Errorf("got\n%s", out)
		}
		for _, want := range []string{"/s/a:", "/s/a/sub:", "x.js (known file: loader)", "test-1"} {
			if !strings.Contains(out, want) {
				t.Errorf("no %q in\n%s", want, out)
			}
		}
	})
	t.Run("many matches are counted, not all listed", func(t *testing.T) {
		var hits []Hit
		for _, n := range strings.Split("a b c d e f g h", " ") {
			hits = append(hits, Hit{"/s/b/" + n, Match{"test-1", "m"}})
		}
		got := ScanFindings("this machine", Scan{Files: files, Hits: hits}, incidents)
		if len(got) != 1 || !strings.Contains(got[0].Detail, "and 3 more") {
			t.Errorf("got %v", got)
		}
	})
	t.Run("a file that was not read is not clean", func(t *testing.T) {
		got := ScanFindings("this machine", Scan{Files: files, Unread: []Unread{{"/s/b/z", "permission denied"}}}, incidents)
		if out := text(got); !strings.Contains(out, "WARN skills-unread") || !strings.Contains(out, "/s/b/z") {
			t.Errorf("got\n%s", out)
		}
	})
	t.Run("a folder that was not searched is named, but asks for nothing", func(t *testing.T) {
		got := ScanFindings("this machine", Scan{Files: files, Unsearched: []Unread{{"/certs", "permission denied"}}}, incidents)
		if out := text(got); !strings.Contains(out, "INFO skills-unsearched") || !strings.Contains(out, "/certs") || strings.Contains(out, "WARN") {
			t.Errorf("got\n%s", out)
		}
	})
	t.Run("a match outside every known skill folder is still a match", func(t *testing.T) {
		got := ScanFindings("this machine", Scan{Files: []string{"/s/x/README.md"}, Hits: []Hit{{"/s/x/README.md", Match{"test-1", "m"}}}}, incidents)
		if len(got) != 1 || got[0].Level != "WARN" || !strings.Contains(got[0].Detail, "/s/x: ") {
			t.Errorf("got %v", got)
		}
	})
	t.Run("nothing found is nothing verified", func(t *testing.T) {
		got := ScanFindings("this machine", Scan{}, incidents)
		if len(got) != 1 || got[0].Level != "INFO" {
			t.Errorf("got %v", got)
		}
	})
}

func TestInside(t *testing.T) {
	for p, want := range map[string]bool{"/s/a/x": true, "/s/a/b/c": true, "/s/a": false, "/s/ab/x": false, "/s/x": false} {
		if got := Inside(p, []string{"/s/a"}); got != want {
			t.Errorf("Inside(%q) = %v", p, got)
		}
	}
}

func TestSourceFindings(t *testing.T) {
	x := NewIndicators([]Incident{testIncident()})
	good := LockEntry{Lock: "/p/skills-lock.json", Name: "pdf", Source: "anthropics/skills", SourceType: "github"}
	bad := LockEntry{Lock: "/p/skills-lock.json", Name: "react", Source: "Mallory/bad-kit", SourceType: "github"}
	site := LockEntry{Lock: "/p/skills-lock.json", Name: "video", Source: "x", SourceType: "well-known", SourceURL: "https://bad-kit.surge.sh/a"}
	if got := SourceFindings("this machine", []LockEntry{good}, x); len(got) != 1 || got[0].Level != "OK" || !strings.HasPrefix(got[0].Detail, "this machine: 1 recorded") {
		t.Errorf("good: %v", got)
	}
	out := text(SourceFindings("this machine", []LockEntry{good, bad, site}, x))
	if strings.Count(out, "WARN skills-source") != 2 || !strings.Contains(out, "react") || !strings.Contains(out, "video") || strings.Contains(out, "OK ") {
		t.Errorf("got\n%s", out)
	}
	if got := SourceFindings("this machine", nil, x); len(got) != 1 || got[0].Level != "INFO" {
		t.Errorf("no lock: %v", got)
	}
}

func TestUpstreamFindings(t *testing.T) {
	entry := func(lock, name, source string) LockEntry {
		return LockEntry{Lock: lock, Name: name, Source: source, SourceType: "github"}
	}
	scan := Scan{
		Files: []string{"/h/.agents/skills/a/SKILL.md", "/h/.agents/skills/a/sub/SKILL.md", "/h/.agents/skills/own/SKILL.md"},
		Blobs: map[string][]string{"/h/.agents/skills/a/SKILL.md": {"1"}, "/h/.agents/skills/a/sub/SKILL.md": {"2"}, "/h/.agents/skills/own/SKILL.md": {"3"}},
	}
	lock := "/h/.agents/.skill-lock.json"
	run := func(entries []LockEntry, published map[string]map[string]bool, failed map[string]string) string {
		return text(UpstreamFindings("/h", entries, scan, nil, published, failed))
	}

	t.Run("published files, nested ones too", func(t *testing.T) {
		out := run([]LockEntry{entry(lock, "a", "o/r")}, map[string]map[string]bool{"o/r": {"1": true, "2": true}}, nil)
		if !strings.Contains(out, "OK   skills-upstream") || strings.Contains(out, "WARN") {
			t.Errorf("got\n%s", out)
		}
		if !strings.Contains(out, "INFO skills-unrecorded") || !strings.Contains(out, "/h/.agents/skills/own") {
			t.Errorf("the skill without a lock entry is not named:\n%s", out)
		}
	})
	t.Run("a changed file", func(t *testing.T) {
		out := run([]LockEntry{entry(lock, "a", "o/r")}, map[string]map[string]bool{"o/r": {"1": true}}, nil)
		if !strings.Contains(out, "WARN skills-upstream") || !strings.Contains(out, "sub/SKILL.md") {
			t.Errorf("got\n%s", out)
		}
	})
	t.Run("a skill that was read in part is not what was published", func(t *testing.T) {
		published := map[string]map[string]bool{"o/r": {"1": true, "2": true}}
		for _, unread := range []string{"/h/.agents/skills/a/run.js", "/h/.agents/skills/a/sub/run.js"} {
			partly := scan
			partly.Unread = []Unread{{unread, "permission denied"}}
			out := text(UpstreamFindings("/h", []LockEntry{entry(lock, "a", "o/r")}, partly, nil, published, nil))
			if !strings.Contains(out, "WARN skills-upstream") || !strings.Contains(out, "/h/.agents/skills/a") || strings.Contains(out, "OK ") {
				t.Errorf("%s: got\n%s", unread, out)
			}
		}
	})
	t.Run("a skill whose SKILL.md was not read is still installed", func(t *testing.T) {
		out := text(UpstreamFindings("/h", []LockEntry{entry(lock, "b", "o/r")}, Scan{Unread: []Unread{{"/h/.agents/skills/b/SKILL.md", "permission denied"}}}, nil,
			map[string]map[string]bool{"o/r": {}}, nil))
		if !strings.Contains(out, "WARN skills-upstream") || strings.Contains(out, "not installed") {
			t.Errorf("got\n%s", out)
		}
	})
	t.Run("two locks claim one folder", func(t *testing.T) {
		out := run([]LockEntry{entry(lock, "a", "o/r"), entry("/h/skills-lock.json", "a", "o/old")},
			map[string]map[string]bool{"o/r": {"1": true, "2": true}, "o/old": {}}, nil)
		if strings.Contains(out, "WARN") {
			t.Errorf("got\n%s", out)
		}
	})
	t.Run("a repository that cannot be read", func(t *testing.T) {
		out := run([]LockEntry{entry(lock, "a", "o/r")}, nil, map[string]string{"o/r": "exit status 128"})
		if !strings.Contains(out, "WARN skills-upstream") || !strings.Contains(out, "o/r") || !strings.Contains(out, "unverified") || strings.Contains(out, "OK ") {
			t.Errorf("got\n%s", out)
		}
	})
	t.Run("a source that is not on GitHub", func(t *testing.T) {
		e := entry(lock, "a", "https://example.com")
		e.SourceType = "well-known"
		if out := run([]LockEntry{e}, nil, nil); !strings.Contains(out, "WARN skills-upstream") || !strings.Contains(out, "unverified") {
			t.Errorf("got\n%s", out)
		}
	})
}
