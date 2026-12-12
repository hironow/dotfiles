package hookpolicy

import (
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/ir"
)

func TestDispatchAfterToolFailure(t *testing.T) {
	if Dispatch(ir.Call{ToolFailed: true}) || !Dispatch(ir.Call{}) {
		t.Error("only successful calls may run a post hook")
	}
}

func TestProgramSelection(t *testing.T) {
	if !Runnable(true, false) || Runnable(true, true) || Runnable(false, false) {
		t.Error("only an absolute PATH result is trusted")
	}
}

func TestFormatterDirectory(t *testing.T) {
	if !CanLocate("/p", false) || CanLocate("p", false) || CanLocate("/p", true) {
		t.Error("registration directory requires an absolute POSIX path")
	}
	if !SameProject("/p", "/p") || SameProject("/p", "/q") {
		t.Error("shim must resolve to the actual working directory")
	}
}

func TestRejectedRewritePassesWithoutEdits(t *testing.T) {
	rewrite := ir.Outcome{Action: ir.Rewrite}
	if got := AfterRewrite(rewrite, false); got != (ir.Outcome{}) {
		t.Errorf("rejected rewrite: %+v", got)
	}
	if got := AfterRewrite(rewrite, true); got != rewrite {
		t.Errorf("accepted rewrite: %+v", got)
	}
}
