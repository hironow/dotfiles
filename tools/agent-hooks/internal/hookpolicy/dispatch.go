package hookpolicy

import (
	"strings"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/ir"
)

func AfterRewrite(outcome ir.Outcome, encodable bool) ir.Outcome {
	if !encodable {
		return ir.Outcome{}
	}
	return outcome
}

// A failed tool left no change for post hooks to process.
func Dispatch(call ir.Call) bool { return !call.ToolFailed }

// Never run a tool found through a working-directory-relative PATH entry.
func Runnable(found, relative bool) bool { return found && !relative }

// A registration-directory hook has no session directory for resolving relative paths.
func CanLocate(path string, windows bool) bool { return !windows && strings.HasPrefix(path, "/") }

func SameProject(real, cwd string) bool { return real == cwd }
