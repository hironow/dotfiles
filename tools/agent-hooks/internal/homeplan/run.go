package homeplan

import (
	"fmt"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

// Run is what one command does, whatever its homes are.
type Run struct {
	// Plans is what each home is planned for.
	Plans Operation
	// Release is where the run gets its release.
	Release ReleaseSource
	// Changes says that the run may change this machine, so it holds the
	// switch lock and first finishes what an earlier run left.
	Changes bool
	// Collects says that the run is about the releases, not about homes.
	Collects bool

	needsRelease bool
}

// ReleaseSource is where a run gets its release.
type ReleaseSource string

const (
	// NoRelease is for a run that gives no home a release.
	NoRelease ReleaseSource = ""
	// Publish builds this checkout's release, unless it is there, and checks it.
	Publish ReleaseSource = "publish"
	// LookUp takes the release that an earlier run published.
	LookUp ReleaseSource = "look up"
)

// RunOf is the run of a command.
func RunOf(command string) (Run, error) {
	switch command {
	case "sync":
		return Run{Plans: Sync, Release: Publish, Changes: true}, nil
	case "install":
		return Run{Plans: Install, Release: Publish, Changes: true, needsRelease: true}, nil
	case "uninstall":
		return Run{Plans: Uninstall, Changes: true}, nil
	case "preview":
		return Run{Plans: Sync, Release: LookUp}, nil
	case "gc":
		return Run{Changes: true, Collects: true}, nil
	}
	return Run{}, fmt.Errorf("unknown operation: %s", command)
}

// Applies says that the run changes its homes, one by one.
func (r Run) Applies() bool { return r.Changes && !r.Collects }

// Refusal says why a run without a release cannot begin, or "" when it can:
// then each home says what it does without one. noRelease is why there is
// none, and empty when there is one.
func (r Run) Refusal(noRelease string) string {
	if r.needsRelease && noRelease != "" {
		return "no release: " + noRelease
	}
	return ""
}

// Recovered is the line that a person reads about a switch that an earlier
// run left.
func Recovered(home string, how switchjournal.Result) string {
	line := "agent-hook: " + home + " recovered: " + string(how.Status)
	if how.Reason != "" {
		line += " (" + how.Reason + ")"
	}
	return line
}

// RecoveryStop says why a run cannot go on after a recovery, or "".
func RecoveryStop(home string, how switchjournal.Result) string {
	if how.Status != switchjournal.Stopped {
		return ""
	}
	return "recovery stopped in " + home + ": " + how.Reason
}
