// Package hookpolicy owns manifest constraints and hook failure decisions.
package hookpolicy

import (
	"fmt"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/ir"
)

// Spec is one hook of manifest.json.
type Spec struct {
	ID              string `json:"id"`
	Event           string `json:"event"`
	Failure         string `json:"failure"`
	DeadlineSeconds int    `json:"deadlineSeconds"`
	// Registered false leaves the hook out of every registration; the binary
	// still runs it when called (selftest, corpora). Absent means true.
	Registered *bool `json:"registered,omitempty"`
}

// The failure modes of manifest.json.
const (
	failClosed = "closed" // input the hook cannot read blocks the call
	failOpen   = "open"   // input the hook cannot read lets the call go on
)

func (s Spec) Validate() error {
	if s.DeadlineSeconds <= 0 || uint64(s.DeadlineSeconds) > uint64((1<<63-1)/time.Second) {
		return fmt.Errorf("manifest.json: hook %s needs a positive deadline in seconds that fits a duration", s.ID)
	}
	if s.Failure != failClosed && s.Failure != failOpen {
		return fmt.Errorf("manifest.json: hook %s has failure mode %q", s.ID, s.Failure)
	}
	return nil
}

func (s Spec) CheckEvent(event string) error {
	if s.Event != event {
		return fmt.Errorf("hook %s runs on %s, not %s", s.ID, s.Event, event)
	}
	return nil
}

func (s Spec) Unreadable() ir.Outcome {
	if s.Failure != failClosed {
		return ir.Outcome{}
	}
	return ir.Outcome{
		Action: ir.Block,
		Rule:   ir.RuleInputUnreadable,
		Reason: "agent-hook could not read the hook input as one JSON value, so no guard ran.",
	}
}

func (spec Spec) Timeout() ir.Outcome {
	if spec.Failure != failClosed {
		return ir.Outcome{}
	}
	return ir.Outcome{
		Action: ir.Block,
		Rule:   ir.RuleHookTimeout,
		Reason: "agent-hook's " + spec.ID + " hook did not finish in time, so the call is blocked.",
	}
}

// BrokenExchange is the outcome of a shim request that breaks the shim
// protocol: the shim and the binary are out of step, so no hook can trust
// what it reads. Before the tool, every hook blocks, open ones (rtk)
// included; after it, nothing runs.
func (spec Spec) BrokenExchange() ir.Outcome {
	if spec.Event != "pre" {
		return ir.Outcome{}
	}
	return ir.Outcome{
		Action: ir.Block,
		Rule:   ir.RuleShimBroken,
		Reason: "agent-hook could not read the shim's request, so no hook ran: the shim and the binary are out of step.",
	}
}

// Failed is the outcome of a hook that failed (panicked).
//
// fixed-guard-failure: a guard blocks the call, as it blocks input it cannot
// read. The old Python guard's own exceptions exited 1, which Claude and Codex
// let through. rtk and the formatter let the call go on, as their scripts did.
func (spec Spec) Failed() ir.Outcome {
	if spec.Failure != failClosed {
		return ir.Outcome{}
	}
	return ir.Outcome{
		Action: ir.Block,
		Rule:   ir.RuleHookFailed,
		Reason: "agent-hook's " + spec.ID + " hook failed, so it could not check the call.",
	}
}

// Schema errors precede mapping errors, even when no mapping was possible.
func Mismatch(schema string, mapping bool) string {
	switch schema {
	case "envelope", "input":
		return schema
	}
	if mapping {
		return "mapping"
	}
	if schema == "unchecked" {
		return schema
	}
	return ""
}
