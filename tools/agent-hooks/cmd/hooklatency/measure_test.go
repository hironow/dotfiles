package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/latency"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/logsink"
)

// recordingCommands simulates formatting and logging, with fixed wall times.
type recordingCommands struct {
	state, file string
	calls       int
	logLines    int
	driftAt     int
	fail        bool
	// initial is what file must hold before every run (it was reset).
	initial        string
	written, later string
}

func (r *recordingCommands) Run(command string, _ []byte) (answer, time.Duration, error) {
	if !strings.HasPrefix(command, `"binary"`) {
		return answer{}, 0, errors.New("unexpected command")
	}
	r.calls++
	if r.fail {
		return answer{}, 0, errors.New("cannot start")
	}
	if r.file != "" {
		content, err := os.ReadFile(r.file)
		if err != nil {
			return answer{}, 0, err
		}
		if string(content) != r.initial {
			return answer{}, 0, errors.New("formatter file was not reset")
		}
		text := r.written
		if r.calls > 1 && r.later != "" {
			text = r.later
		}
		if text != "" {
			if err := os.WriteFile(r.file, []byte(text), 0o600); err != nil {
				return answer{}, 0, err
			}
		}
	}
	dir := logsink.LogsDir(r.state)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return answer{}, 0, err
	}
	path := filepath.Join(dir, "2026-11-05.jsonl")
	previous, _ := os.ReadFile(path)
	if err := os.WriteFile(path, append(previous, strings.Repeat("{}\n", r.logLines)...), 0o600); err != nil {
		return answer{}, 0, err
	}
	var result answer
	if r.calls == r.driftAt {
		result.stderr = "changed stderr\n"
	}
	return result, 2 * time.Millisecond, nil
}

func trial(t *testing.T) (measurement, *recordingCommands) {
	t.Helper()
	dir := t.TempDir()
	runner := &recordingCommands{state: dir, logLines: 1, initial: "hello\n"}
	return measurement{config: options{runs: 3, binary: "binary", project: dir}, runner: runner, files: dir, state: dir}, runner
}

func TestEachRoundResetsTheFormatterInput(t *testing.T) {
	m, runner := trial(t)
	cases := []latency.Case{{
		Name: "claude/post/formatter/md", Harness: "claude", Event: "post", Hook: "formatter",
		FileName: "notes.md", Content: "hello\n", Reset: true,
	}}
	runner.file = filepath.Join(m.files, "notes.md")
	runner.written = "formatted\n"
	rows, err := m.run(cases)
	if err != nil {
		t.Fatal(err)
	}
	if runner.calls != 4 {
		t.Errorf("calls = %d, want warm-up and 3 rounds", runner.calls)
	}
	if len(rows) != 1 ||
		!slices.Equal(rows[0].Binary, []time.Duration{2 * time.Millisecond, 2 * time.Millisecond, 2 * time.Millisecond}) {
		t.Errorf("timed samples must exclude warm-ups: %+v", rows)
	}
}

func TestMeasurementRejectsMissingExtraLogsAndChangingAnswers(t *testing.T) {
	for _, test := range []struct {
		name     string
		logLines int
		driftAt  int
		fail     bool
		want     string
	}{
		{"missing log", 0, 0, false, "log grew by 0"},
		{"extra log", 2, 0, false, "log grew by 2"},
		{"binary drift", 1, 3, false, "changed stderr"},
		{"last round drift", 1, 4, false, "changed stderr"},
		{"cannot start", 1, 0, true, "cannot start"},
	} {
		t.Run(test.name, func(t *testing.T) {
			m, runner := trial(t)
			runner.logLines, runner.driftAt, runner.fail = test.logLines, test.driftAt, test.fail
			_, err := m.run(latency.Cases()[:1])
			if err == nil || !strings.Contains(err.Error(), "claude/pre/command-guard/pass") || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error = %v, want case name and %q", err, test.want)
			}
		})
	}
}

func TestSameAnswerReadsStdoutAsAHarnessReadsIt(t *testing.T) {
	spaced := `{"hookSpecificOutput": {"hookEventName": "PreToolUse", "updatedInput": {"command": "rtk git status"}}}` + "\n"
	compact := `{"hookSpecificOutput":{"hookEventName":"PreToolUse","updatedInput":{"command":"rtk git status"}}}` + "\n"
	cases := []struct {
		name string
		a, b answer
		want bool
	}{
		// Python's json.dumps spaces its separators; the binary does not.
		{"the same JSON, spaced and compact", answer{stdout: spaced}, answer{stdout: compact}, true},
		{"another JSON value", answer{stdout: spaced}, answer{stdout: strings.Replace(compact, "rtk git", "git", 1)}, false},
		{"the same text", answer{exit: 2, stderr: "blocked\n"}, answer{exit: 2, stderr: "blocked\n"}, true},
		{"another exit code", answer{exit: 2}, answer{exit: 0}, false},
		{"another stderr", answer{stderr: "a"}, answer{stderr: "b"}, false},
		{"stdout that is not JSON", answer{stdout: "x \n"}, answer{stdout: "x\n"}, false},
	}
	for _, c := range cases {
		if got := sameAnswer(c.a, c.b); got != c.want {
			t.Errorf("%s: sameAnswer = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestMeasurementRejectsAFormatterThatDoesNotFormat(t *testing.T) {
	goCase := latency.Case{
		Name: "claude/post/formatter/go", Harness: "claude", Event: "post", Hook: "formatter",
		FileName: "x.go", Content: "hello\n", Reset: true, Changes: true,
	}
	for _, test := range []struct {
		name, written, later, want string
	}{
		{"missing formatter", "", "", "left x.go as it was"},
		{"changed after warm-up", "formatted\n", "drifted\n", "the binary left x.go"},
		{"stable result", "formatted\n", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			m, runner := trial(t)
			runner.file = filepath.Join(m.files, "x.go")
			runner.written, runner.later = test.written, test.later
			_, err := m.run([]latency.Case{goCase})
			if test.want == "" {
				if err != nil {
					t.Fatalf("run: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), goCase.Name) || !strings.Contains(err.Error(), test.want) {
				t.Errorf("error = %v, want the case and %q", err, test.want)
			}
		})
	}
}

func TestMeasurementRejectsAnAnswerThatTimesSomethingElse(t *testing.T) {
	rtk := latency.Case{
		Name: "claude/pre/rtk/git-status", Harness: "claude", Event: "pre", Hook: "rtk",
		Command: "git status", Want: latency.WantRewrite,
	}
	// given rtk missing from PATH: the hook fails open and prints nothing
	m, _ := trial(t)
	_, err := m.run([]latency.Case{rtk})
	// then the measurement stops, since it would time no rewrite
	if err == nil || !strings.Contains(err.Error(), rtk.Name) || !strings.Contains(err.Error(), "rewrite") {
		t.Errorf("error = %v, want the case and that rtk did not rewrite", err)
	}
}
