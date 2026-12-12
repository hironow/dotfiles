package hookpolicy

import (
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/ir"
)

func TestManifestBounds(t *testing.T) {
	const maxSeconds = int((1<<63 - 1) / time.Second)
	for _, tc := range []struct {
		seconds int
		mode    string
		valid   bool
	}{
		{0, "open", false},
		{-1, "closed", false},
		{1, "open", true},
		{maxSeconds, "closed", true},
		{maxSeconds + 1, "open", false},
		{1, "", false},
	} {
		s := Spec{DeadlineSeconds: tc.seconds, Failure: tc.mode}
		if (s.Validate() == nil) != tc.valid {
			t.Errorf("unexpected validation: %+v", tc)
		}
	}
}

func TestFailureModes(t *testing.T) {
	pre := Spec{Event: "pre", Failure: "open"}
	post := Spec{Event: "post", Failure: "closed"}
	if pre.BrokenExchange().Rule != ir.RuleShimBroken || post.BrokenExchange() != (ir.Outcome{}) {
		t.Fatal("only a broken pre-hook exchange must block, even when the hook fails open")
	}
	if pre.Unreadable() != (ir.Outcome{}) || pre.Timeout() != (ir.Outcome{}) {
		t.Fatal("open hook blocked on missing input or timeout")
	}
	if post.Unreadable().Rule != ir.RuleInputUnreadable || post.Timeout().Rule != ir.RuleHookTimeout {
		t.Fatal("closed hook lost failure reason")
	}
	if post.CheckEvent("post") != nil || post.CheckEvent("pre") == nil {
		t.Fatal("wrong event accepted or matching event rejected")
	}
}

func TestMismatchPriority(t *testing.T) {
	for _, tc := range []struct {
		schema  string
		mapping bool
		want    string
	}{
		{"envelope", true, "envelope"},
		{"input", true, "input"},
		{"unchecked", true, "mapping"},
		{"unchecked", false, "unchecked"},
		{"conforms", false, ""},
		{"conforms", true, "mapping"},
	} {
		if got := Mismatch(tc.schema, tc.mapping); got != tc.want {
			t.Errorf("%+v: got %q", tc, got)
		}
	}
}

func TestFailedOutcomeBlocksOnlyForAClosedHook(t *testing.T) {
	// fixed-guard-failure: the answers above do not show the rule, so the
	// outcome itself is pinned here.
	closed := (Spec{ID: "files-guard", Failure: "closed"}).Failed()
	want := ir.Outcome{
		Action: ir.Block,
		Rule:   "hook.failed",
		Reason: "agent-hook's files-guard hook failed, so it could not check the call.",
	}
	if closed != want {
		t.Errorf("closed hook: %+v, want %+v", closed, want)
	}
	if open := (Spec{ID: "rtk", Failure: "open"}).Failed(); open != (ir.Outcome{}) {
		t.Errorf("open hook: %+v, want a pass", open)
	}
}
