package fake_test

import (
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/fake"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/process"
)

func TestMachineRunUnexpectedCommandAfterReplay(t *testing.T) {
	command := process.Command{Path: "fixture"}
	m := &fake.Machine{Replay: []fake.Invocation{{Command: command}}}
	if _, err := m.Run(command); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Run(command); err == nil || len(m.Done()) == 0 {
		t.Fatalf("unexpected command: err = %v, replay problems = %v", err, m.Done())
	}
}

func TestMachineRunMatchesRecordedCommand(t *testing.T) {
	command := process.Command{Path: "fixture", Args: []string{"label", "item"}, Stdin: []byte("input"), Timeout: time.Second, Dir: "work"}
	for _, tc := range []struct {
		name     string
		anyArgv0 bool
		change   func(*process.Command)
		match    bool
	}{
		{name: "exact", match: true},
		{name: "path", change: func(c *process.Command) { c.Path = "other" }},
		{name: "strict argv0", change: func(c *process.Command) { c.Args = []string{"other", "item"} }},
		{name: "unchecked argv0", anyArgv0: true, change: func(c *process.Command) { c.Args = []string{"other", "item"} }, match: true},
		{name: "argument after unchecked argv0", anyArgv0: true, change: func(c *process.Command) { c.Args = []string{"label", "other"} }},
		{name: "stdin", change: func(c *process.Command) { c.Stdin = []byte("other") }},
		{name: "timeout", change: func(c *process.Command) { c.Timeout = 0 }},
		{name: "combined", change: func(c *process.Command) { c.Combined = true }},
		{name: "directory", change: func(c *process.Command) { c.Dir = "other" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &fake.Machine{Replay: []fake.Invocation{{Command: command, AnyArgv0: tc.anyArgv0, Result: process.Result{Exit: 7}}}}
			actual := command
			if tc.change != nil {
				tc.change(&actual)
			}
			result, err := m.Run(actual)
			if tc.match {
				if err != nil || result.Exit != 7 || len(m.Done()) != 0 {
					t.Fatalf("matching command: exit %d, err %v, problems %v", result.Exit, err, m.Done())
				}
			} else if err == nil || len(m.Done()) == 0 {
				t.Fatalf("different command: err %v, problems %v", err, m.Done())
			}
		})
	}
}

func TestMachineRunAnyArgv0NeedsBothArgumentLists(t *testing.T) {
	for _, tc := range []struct {
		name             string
		actual, recorded []string
	}{
		{"no actual argv0", nil, []string{"label"}},
		{"no recorded argv0", []string{"label"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := &fake.Machine{Replay: []fake.Invocation{{Command: process.Command{Path: "fixture", Args: tc.recorded}, AnyArgv0: true}}}
			if _, err := m.Run(process.Command{Path: "fixture", Args: tc.actual}); err == nil || len(m.Done()) == 0 {
				t.Fatalf("missing argv0: err %v, problems %v", err, m.Done())
			}
		})
	}
}
