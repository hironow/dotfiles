package verdict

import "strings"

// SplitLines reads a program's output as lines, with no empty last line. The
// hosts write \r\n on Windows, so both endings read the same.
func SplitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.TrimSuffix(text, "\n")
	if text == "" {
		return nil
	}
	return strings.Split(text, "\n")
}

// Check names one of the three live checks.
type Check string

// The checks `jev verify` can run.
const (
	ClaudeCheck   Check = "claude"
	PiCheck       Check = "pi"
	HeadroomCheck Check = "headroom"
)

// Target names the program one headroom check drives.
type Target string

// The programs the headroom check can drive.
const (
	ClaudeTarget Target = "claude"
	CodexTarget  Target = "codex"
	RtkTarget    Target = "rtk"
)

// Plan is what a `jev verify` command line asks for.
type Plan struct {
	Check Check
	// Targets are the programs a headroom check drives, in the order given.
	Targets []Target
}

// ParseVerify reads the words after `jev verify`. The second result is false
// for a line this command cannot run, and the caller then shows the usage.
func ParseVerify(argv []string) (Plan, bool) {
	if len(argv) == 0 {
		return Plan{}, false
	}
	switch Check(argv[0]) {
	case ClaudeCheck, PiCheck:
		if len(argv) > 1 {
			return Plan{}, false
		}
		return Plan{Check: Check(argv[0])}, true
	case HeadroomCheck:
		targets, ok := headroomTargets(argv[1:])
		if !ok {
			return Plan{}, false
		}
		return Plan{Check: HeadroomCheck, Targets: targets}, true
	}
	return Plan{}, false
}

// headroomTargets reads the words after `headroom`. With none, every target is
// checked.
func headroomTargets(argv []string) ([]Target, bool) {
	if len(argv) == 0 {
		return []Target{ClaudeTarget, CodexTarget, RtkTarget}, true
	}
	targets := make([]Target, 0, len(argv))
	for _, word := range argv {
		switch Target(word) {
		case ClaudeTarget, CodexTarget, RtkTarget:
			targets = append(targets, Target(word))
		default:
			return nil, false
		}
	}
	return targets, true
}

// ReportLines is what one report prints. The target names the program the
// report is about; an empty one is left out, as the checks that drive a single
// program do.
func ReportLines(target string, report Report) []string {
	first := strings.ToUpper(string(report.Status)) + ": " + report.Reason
	if target != "" {
		first = target + ": " + first
	}
	lines := make([]string, 0, len(report.Evidence)+1)
	lines = append(lines, first)
	for _, line := range report.Evidence {
		lines = append(lines, "  "+line)
	}
	return lines
}

// Stop names a precondition a live check needs before it can run.
type Stop int

// The preconditions, in the order a check meets them.
const (
	// NoPiKey: Jev cannot pick an effort for the Pi worker.
	NoPiKey Stop = iota
	// NoPiExtension: the key would never reach Pi.
	NoPiExtension
	// NoHeadroomKey: the worker hook would rewrite nothing.
	NoHeadroomKey
	// NoHeadroom: the proxy the check needs is not installed.
	NoHeadroom
	// NoRtk: the counter the check reads is not installed.
	NoRtk
)

// Stopped is the report for a precondition that is not met. Nothing ran, so
// none of these says anything about the code under test.
func Stopped(cause Stop) Report {
	switch cause {
	case NoPiKey:
		return Report{Blocked, "no TYPESAFE_API_KEY: Jev cannot pick an effort", nil}
	case NoPiExtension:
		return Report{Blocked, "the Jev Pi extension is not installed: run just pi-extensions-install", nil}
	case NoHeadroomKey:
		return Report{Blocked, "no TYPESAFE_API_KEY: the worker hook rewrites nothing", nil}
	case NoHeadroom:
		return Report{Blocked, "headroom not found (mise installs pypi:headroom-ai)", nil}
	case NoRtk:
		return Report{Blocked, "rtk not found (mise installs rtk)", nil}
	}
	return Report{Blocked, "a precondition of the check is not met", nil}
}

// PiRecorded says whether a Pi probe left anything behind. A model can ignore
// the probe prompt, which happens after a provider switch; then nothing at all
// is recorded and the probe is worth running once more.
func PiRecorded(metas []WorkerMeta, subagentCalls int, errors []string) bool {
	return len(metas) > 0 || subagentCalls > 0 || len(errors) > 0
}

// SubagentRecord names the two files one delegated run leaves behind.
type SubagentRecord struct {
	// Transcript holds the run's requests, Meta the sidecar beside it.
	Transcript, Meta string
}

// SubagentRecords picks the delegated runs out of a directory listing.
func SubagentRecords(names []string) []SubagentRecord {
	var found []SubagentRecord
	for _, name := range names {
		if !strings.HasPrefix(name, "agent-") || !strings.HasSuffix(name, ".jsonl") {
			continue
		}
		found = append(found, SubagentRecord{
			Transcript: name,
			Meta:       strings.TrimSuffix(name, ".jsonl") + ".meta.json",
		})
	}
	return found
}

// WorkerMetaFiles picks the worker records out of a listing of one Pi session's
// artifacts.
func WorkerMetaFiles(names []string) []string {
	return suffixed(names, "_meta.json")
}

// TranscriptFiles picks the session transcripts out of a listing.
func TranscriptFiles(names []string) []string {
	return suffixed(names, ".jsonl")
}

func suffixed(names []string, suffix string) []string {
	var found []string
	for _, name := range names {
		if strings.HasSuffix(name, suffix) {
			found = append(found, name)
		}
	}
	return found
}

// OwnSessions picks, out of a listing of Pi's sessions, those a run in a
// directory of this name started.
func OwnSessions(names []string, cwdName string) []string {
	var found []string
	for _, name := range names {
		if SameSession(name, cwdName) {
			found = append(found, name)
		}
	}
	return found
}

// MiseWhich is the path a finished `mise which <tool>` named. The second
// result is false when the run failed or named nothing.
func MiseWhich(returnCode int, out string) (string, bool) {
	if returnCode != 0 {
		return "", false
	}
	path := strings.TrimSpace(out)
	return path, path != ""
}

// RtkCount is rtk's count of commands from a finished `rtk gain` run. It is
// Unknown when the run failed or its answer could not be read.
func RtkCount(returnCode int, out string) int {
	if returnCode != 0 {
		return Unknown
	}
	if read, ok := RtkCommands(out); ok {
		return read
	}
	return Unknown
}
