package verdict_test

import (
	"reflect"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/verdict"
)

func TestSplitLines(t *testing.T) {
	for _, one := range []struct {
		name string
		text string
		want []string
	}{
		{"nothing", "", nil},
		{"one newline only", "\n", nil},
		{"one line without an ending", "a", []string{"a"}},
		{"a trailing newline is not a line", "a\nb\n", []string{"a", "b"}},
		{"windows endings", "a\r\nb\r\n", []string{"a", "b"}},
		{"an empty line in the middle is kept", "a\n\nb", []string{"a", "", "b"}},
		{"only the last newline is dropped", "a\n\n", []string{"a", ""}},
	} {
		t.Run(one.name, func(t *testing.T) {
			if lines := verdict.SplitLines(one.text); !reflect.DeepEqual(lines, one.want) {
				t.Fatalf("lines = %q, want %q", lines, one.want)
			}
		})
	}
}

func TestParseVerify(t *testing.T) {
	for _, one := range []struct {
		name string
		argv []string
		want verdict.Plan
		ok   bool
	}{
		{"nothing", nil, verdict.Plan{}, false},
		{"unknown", []string{"nothing"}, verdict.Plan{}, false},
		{"claude", []string{"claude"}, verdict.Plan{Check: verdict.ClaudeCheck}, true},
		{"claude with a word after it", []string{"claude", "extra"}, verdict.Plan{}, false},
		{"pi", []string{"pi"}, verdict.Plan{Check: verdict.PiCheck}, true},
		{"pi with a word after it", []string{"pi", "extra"}, verdict.Plan{}, false},
		{"every headroom target", []string{"headroom"}, verdict.Plan{
			Check:   verdict.HeadroomCheck,
			Targets: []verdict.Target{verdict.ClaudeTarget, verdict.CodexTarget, verdict.RtkTarget},
		}, true},
		{"two headroom targets, in the order given", []string{"headroom", "rtk", "codex"}, verdict.Plan{
			Check:   verdict.HeadroomCheck,
			Targets: []verdict.Target{verdict.RtkTarget, verdict.CodexTarget},
		}, true},
		{"the same target twice", []string{"headroom", "rtk", "rtk"}, verdict.Plan{
			Check:   verdict.HeadroomCheck,
			Targets: []verdict.Target{verdict.RtkTarget, verdict.RtkTarget},
		}, true},
		{"an unknown headroom target", []string{"headroom", "nothing"}, verdict.Plan{}, false},
		{"an unknown target among known ones", []string{"headroom", "rtk", "nothing"}, verdict.Plan{}, false},
		{"the check's own name is not a target", []string{"headroom", "headroom"}, verdict.Plan{}, false},
	} {
		t.Run(one.name, func(t *testing.T) {
			plan, ok := verdict.ParseVerify(one.argv)
			if ok != one.ok {
				t.Fatalf("ok = %v, want %v", ok, one.ok)
			}
			if !reflect.DeepEqual(plan, one.want) {
				t.Fatalf("plan = %+v, want %+v", plan, one.want)
			}
		})
	}
}

func TestReportLines(t *testing.T) {
	for _, one := range []struct {
		name   string
		target string
		report verdict.Report
		want   []string
	}{
		{"no target", "", verdict.Report{Status: verdict.Pass, Reason: "all good"}, []string{"PASS: all good"}},
		{"a target", "rtk", verdict.Report{Status: verdict.Fail, Reason: "no"}, []string{"rtk: FAIL: no"}},
		{
			"evidence is indented", "",
			verdict.Report{Status: verdict.Blocked, Reason: "stopped", Evidence: []string{"one", "two"}},
			[]string{"BLOCKED: stopped", "  one", "  two"},
		},
		{
			"an unknown status is printed as it stands", "",
			verdict.Report{Status: verdict.Status("odd"), Reason: "x"},
			[]string{"ODD: x"},
		},
	} {
		t.Run(one.name, func(t *testing.T) {
			if lines := verdict.ReportLines(one.target, one.report); !reflect.DeepEqual(lines, one.want) {
				t.Fatalf("lines = %q, want %q", lines, one.want)
			}
		})
	}
}

func TestStoppedIsAlwaysBlockedAndSaysWhatToDo(t *testing.T) {
	for _, cause := range []verdict.Stop{
		verdict.NoPiKey, verdict.NoPiExtension, verdict.NoHeadroomKey, verdict.NoHeadroom, verdict.NoRtk,
	} {
		report := verdict.Stopped(cause)
		if report.Status != verdict.Blocked {
			t.Fatalf("%d: status = %s, want blocked", cause, report.Status)
		}
		if report.Reason == "" || report.Evidence != nil {
			t.Fatalf("%d: report = %+v, want a reason and no evidence", cause, report)
		}
	}
	if verdict.Stopped(verdict.NoPiKey).Reason == verdict.Stopped(verdict.NoHeadroomKey).Reason {
		t.Fatal("the two missing-key reasons say the same thing")
	}
}

func TestPiRecorded(t *testing.T) {
	meta := []verdict.WorkerMeta{{Agent: "worker"}}
	for _, one := range []struct {
		name   string
		metas  []verdict.WorkerMeta
		calls  int
		errors []string
		want   bool
	}{
		{"nothing at all", nil, 0, nil, false},
		{"a worker record", meta, 0, nil, true},
		{"a subagent call", nil, 1, nil, true},
		{"a provider error", nil, 0, []string{"429"}, true},
		{"a negative count is no call", nil, -1, nil, false},
	} {
		t.Run(one.name, func(t *testing.T) {
			if got := verdict.PiRecorded(one.metas, one.calls, one.errors); got != one.want {
				t.Fatalf("recorded = %v, want %v", got, one.want)
			}
		})
	}
}

func TestSubagentRecords(t *testing.T) {
	got := verdict.SubagentRecords([]string{
		"agent-1.jsonl", "agent-1.meta.json", "agent-2.jsonl",
		"other.jsonl", "agent-3.txt", "agent-.jsonl", "subagents",
	})
	want := []verdict.SubagentRecord{
		{Transcript: "agent-1.jsonl", Meta: "agent-1.meta.json"},
		{Transcript: "agent-2.jsonl", Meta: "agent-2.meta.json"},
		{Transcript: "agent-.jsonl", Meta: "agent-.meta.json"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("records = %+v, want %+v", got, want)
	}
	if verdict.SubagentRecords(nil) != nil {
		t.Fatal("an empty listing has records")
	}
}

func TestWorkerMetaFiles(t *testing.T) {
	got := verdict.WorkerMetaFiles([]string{"a_meta.json", "b.json", "_meta.json", "c_meta.jsonl"})
	if want := []string{"a_meta.json", "_meta.json"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("files = %q, want %q", got, want)
	}
}

func TestTranscriptFiles(t *testing.T) {
	got := verdict.TranscriptFiles([]string{"a.jsonl", "subagent-artifacts", "b.json", ".jsonl"})
	if want := []string{"a.jsonl", ".jsonl"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("files = %q, want %q", got, want)
	}
}

func TestOwnSessionsTakesTheExactNameOnly(t *testing.T) {
	got := verdict.OwnSessions([]string{"run-1", "run-10", "x-run-1", "run-1x"}, "run-1")
	if want := []string{"run-1"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("sessions = %q, want %q", got, want)
	}
	if verdict.OwnSessions([]string{"run-2"}, "run-1") != nil {
		t.Fatal("a listing of other runs has sessions of this one")
	}
}

func TestMiseWhich(t *testing.T) {
	for _, one := range []struct {
		name string
		code int
		out  string
		want string
		ok   bool
	}{
		{"a path", 0, "/opt/rtk\n", "/opt/rtk", true},
		{"surrounding space", 0, "  /opt/rtk  \r\n", "/opt/rtk", true},
		{"a failed run", 1, "/opt/rtk\n", "", false},
		{"nothing named", 0, "  \n", "", false},
	} {
		t.Run(one.name, func(t *testing.T) {
			path, ok := verdict.MiseWhich(one.code, one.out)
			if path != one.want || ok != one.ok {
				t.Fatalf("path, ok = %q, %v, want %q, %v", path, ok, one.want, one.ok)
			}
		})
	}
}

func TestRtkCount(t *testing.T) {
	for _, one := range []struct {
		name string
		code int
		out  string
		want int
	}{
		{"a count", 0, `{"summary":{"total_commands":3}}`, 3},
		{"no commands", 0, `{"summary":{"total_commands":0}}`, 0},
		{"a failed run", 1, `{"summary":{"total_commands":3}}`, verdict.Unknown},
		{"an answer that is not JSON", 0, "boom", verdict.Unknown},
		{"an answer without the count", 0, `{"summary":{}}`, verdict.Unknown},
	} {
		t.Run(one.name, func(t *testing.T) {
			if got := verdict.RtkCount(one.code, one.out); got != one.want {
				t.Fatalf("count = %d, want %d", got, one.want)
			}
		})
	}
}
