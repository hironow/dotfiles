package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/latency"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/logsink"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/toolhookcorpus"
)

func execute(config options, cases []latency.Case) ([]latency.Row, error) {
	project, err := projectDirectory(config.project)
	if err != nil {
		return nil, err
	}
	config.project = project
	root, err := os.MkdirTemp("", "hooklatency-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(root)
	files, state := filepath.Join(root, "files"), filepath.Join(root, "state")
	for _, path := range []string{files, state} {
		if err := os.Mkdir(path, 0o700); err != nil {
			return nil, err
		}
	}
	if err := prepareFileLog(state); err != nil {
		return nil, err
	}
	// Use one state directory, one Python environment for the
	// formatter's `uv run`, and one ruff cache, all temporary: the binary's
	// file log, the project's .venv, and its .ruff_cache stay untouched. uv's
	// own cache is the user's, which uv only adds to: a temporary one would
	// need the network to install ruff again.
	env := os.Environ()
	for key, value := range map[string]string{
		"XDG_STATE_HOME":         state,
		"UV_PROJECT_ENVIRONMENT": filepath.Join(root, "venv"),
		"RUFF_CACHE_DIR":         filepath.Join(root, "ruff-cache"),
	} {
		env = environmentWith(env, key, value)
	}
	if config.binary == "" {
		config.binary = filepath.Join(root, "agent-hook")
		if err := buildBinary(config.binary, env); err != nil {
			return nil, err
		}
	}
	config.binary, err = filepath.Abs(config.binary)
	if err != nil {
		return nil, err
	}
	m := measurement{config: config, runner: shellRunner{project: project, env: env}, files: files, state: state}
	return m.run(cases)
}

// prepareFileLog makes the binary's log directory and salt under state with
// the binary's own code. The binary writes its line after the answer and drops
// it past the logging deadline; making these on its first run can pass that
// deadline. With them ready, every run only appends its line.
func prepareFileLog(state string) error {
	owner, err := logsink.CurrentOwner()
	if err != nil {
		return fmt.Errorf("prepare the binary's file log: %w", err)
	}
	sink, err := logsink.OpenFileSink(state, owner)
	if err != nil {
		return fmt.Errorf("prepare the binary's file log: %w", err)
	}
	defer sink.Close()
	if _, ok := sink.Salt(); !ok {
		return errors.New("prepare the binary's file log: no salt")
	}
	return nil
}

type measurement struct {
	config       options
	runner       commandRunner
	files, state string
}

type preparedCase struct {
	latency.Case
	payload  []byte
	expected answer
	// Every round must reproduce the warm-up output.
	formatted string
	row       latency.Row
}

func (m measurement) warm(cases []latency.Case) ([]preparedCase, error) {
	var prepared []preparedCase
	for _, c := range cases {
		payload, err := json.Marshal(c.Payload(m.config.project, filepath.Join(m.files, c.FileName), filepath.Join(m.files, "transcript.jsonl")))
		if err != nil {
			return nil, fmt.Errorf("%s payload: %w", c.Name, err)
		}
		p := preparedCase{Case: c, payload: payload, row: latency.Row{Name: c.Name}}
		expected, after, _, err := m.sample(p)
		if err != nil {
			return nil, fmt.Errorf("%s warm-up: %w", c.Name, err)
		}
		// A missing formatter or rtk would time an empty operation.
		if err := c.Shows(latency.Answer{Exit: expected.exit, Stdout: expected.stdout, Stderr: expected.stderr}); err != nil {
			return nil, fmt.Errorf("%s warm-up: %w", c.Name, err)
		}
		if err := c.WarmFile(after); err != nil {
			return nil, err
		}
		p.expected, p.formatted = expected, after
		prepared = append(prepared, p)
	}
	return prepared, nil
}

func (m measurement) run(cases []latency.Case) ([]latency.Row, error) {
	prepared, err := m.warm(cases)
	if err != nil {
		return nil, err
	}
	for round := 1; round <= m.config.runs; round++ {
		for i := range prepared {
			p := &prepared[i]
			elapsed, err := m.checked(*p)
			if err != nil {
				return nil, fmt.Errorf("%s round %d: %w", p.Name, round, err)
			}
			p.row.Binary = append(p.row.Binary, elapsed)
		}
	}
	rows := make([]latency.Row, 0, len(prepared))
	for _, p := range prepared {
		rows = append(rows, p.row)
	}
	return rows, nil
}

func (m measurement) checked(p preparedCase) (time.Duration, error) {
	got, after, elapsed, err := m.sample(p)
	if err != nil {
		return 0, err
	}
	if err := p.CheckFile(after, p.formatted); err != nil {
		return 0, err
	}
	if !sameAnswer(got, p.expected) {
		return 0, fmt.Errorf("answer mismatch:\n- warm-up: exit=%d stdout=%q stderr=%q\n+ got: exit=%d stdout=%q stderr=%q",
			p.expected.exit, p.expected.stdout, p.expected.stderr, got.exit, got.stdout, got.stderr)
	}
	return elapsed, nil
}

// sameAnswer reports whether two answers are the same as a harness reads
// them: the exit code and stderr byte for byte, and stdout byte for byte or,
// when both are JSON, as the same value (toolhookcorpus.SameJSON, as the
// parity corpora compare).
func sameAnswer(a, b answer) bool {
	switch latency.CompareAnswer(latency.Answer{Exit: a.exit, Stdout: a.stdout, Stderr: a.stderr}, latency.Answer{Exit: b.exit, Stdout: b.stdout, Stderr: b.stderr}) {
	case latency.Different:
		return false
	case latency.Equal:
		return true
	}
	same, err := toolhookcorpus.SameJSON([]byte(a.stdout), []byte(b.stdout))
	return err == nil && same
}

// sample runs one side once. For a formatter case it resets the file before
// and reads it after, both outside the timed span, and returns what the run
// left in it.
func (m measurement) sample(p preparedCase) (answer, string, time.Duration, error) {
	file := filepath.Join(m.files, p.FileName)
	if p.Reset {
		if err := os.WriteFile(file, []byte(p.Content), 0o600); err != nil {
			return answer{}, "", 0, fmt.Errorf("reset formatter file: %w", err)
		}
	}
	command := p.BinaryCommand(m.config.binary)
	before, err := countLogLines(m.state)
	if err != nil {
		return answer{}, "", 0, err
	}
	got, elapsed, err := m.runner.Run(command, p.payload)
	if err != nil {
		return answer{}, "", 0, fmt.Errorf("run %s: %w", command, err)
	}
	after, err := countLogLines(m.state)
	if err != nil {
		return answer{}, "", 0, err
	}
	if err := latency.CheckLogGrowth(before, after); err != nil {
		return answer{}, "", 0, err
	}
	left := ""
	if p.Reset {
		content, err := os.ReadFile(file)
		if err != nil {
			return answer{}, "", 0, fmt.Errorf("read formatter file: %w", err)
		}
		left = string(content)
	}
	return got, left, elapsed, nil
}

func countLogLines(state string) (int, error) {
	paths, err := filepath.Glob(filepath.Join(logsink.LogsDir(state), "*.jsonl"))
	if err != nil {
		return 0, err
	}
	count := 0
	for _, path := range paths {
		contents, err := os.ReadFile(path)
		if err != nil {
			return 0, fmt.Errorf("count log lines: %w", err)
		}
		count += bytes.Count(contents, []byte{'\n'})
	}
	return count, nil
}
