package verdict

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// WorkerMeta is one record pi-subagents wrote for a worker run.
type WorkerMeta struct {
	Agent string `json:"agent"`
	Model string `json:"model"`
	// ExitCode is absent when the run left none behind.
	ExitCode *int `json:"exitCode"`
}

// effortSuffix is the effort Jev picked, as the worker's model carries it.
func effortSuffix() *regexp.Regexp {
	return regexp.MustCompile(`:(medium|high)$`)
}

// usageLimit matches the provider errors that stop a session.
func usageLimit() *regexp.Regexp {
	return regexp.MustCompile(`\b429\b|rate_limit|insufficient_quota|RESOURCE_EXHAUSTED`)
}

// attribution: pi-background-tasks before 2.6.9 refuses Sonnet 5.5 on the
// anthropic provider.
func attribution() *regexp.Regexp {
	return regexp.MustCompile(`no Claude Code model policy`)
}

// Unknown says a count was not taken.
const Unknown = -1

// AnalyzePi is the verdict of the Pi check: what the run's exit, its standard
// error, the worker records and the session's own provider errors prove.
func AnalyzePi(returnCode int, stderr string, metas []WorkerMeta, subagentCalls int, errors []string) Report {
	if len(metas) == 0 {
		recorded := strings.Join(errors, "\n")
		refused := attribution()
		if refused.MatchString(recorded) || refused.MatchString(stderr) {
			return Report{Blocked, "pi-background-tasks refused Sonnet 5.5 on the anthropic provider " +
				"(older than 2.6.9); run just harden-env, then pi update --extensions", nil}
		}
		limit := usageLimit()
		if limit.MatchString(recorded) || (returnCode != 0 && limit.MatchString(stderr)) {
			return Report{Blocked, "a usage limit stopped the session before a worker ran", nil}
		}
		if subagentCalls == 0 {
			// The model only said it launched one, which happens after a
			// provider switch: nothing was learned, so this is not a defect.
			return Report{Blocked, "the session made no subagent call (the model did not follow the probe prompt); rerun", nil}
		}
		return Report{Fail, "no worker ran: pi-subagents recorded no run for this session", nil}
	}
	evidence := make([]string, 0, len(metas))
	for _, meta := range metas {
		evidence = append(evidence, fmt.Sprintf("worker %s: %s (exit %s)",
			orUnknown(meta.Agent), orUnknown(meta.Model), shownExit(meta.ExitCode)))
	}
	picks := make([]string, 0, len(metas))
	jevEffort := effortSuffix()
	for _, meta := range metas {
		suffix := jevEffort.FindStringSubmatch(meta.Model)
		if suffix == nil {
			return Report{Fail, fmt.Sprintf("a worker ran as %s without a Jev effort suffix",
				orModel(meta.Model)), evidence}
		}
		if meta.ExitCode == nil || *meta.ExitCode != 0 {
			return Report{Fail, fmt.Sprintf("the worker on %s did not finish (exit %s)",
				meta.Model, shownExit(meta.ExitCode)), evidence}
		}
		picks = append(picks, suffix[1])
	}
	for _, pick := range picks {
		if pick == "high" {
			return Report{Pass, "a worker ran at the effort Jev picked (high, above the session's medium)", evidence}
		}
	}
	return Report{Partial, "workers ran at medium, the session's own effort: the pick cannot be told apart", evidence}
}

// SameSession says whether a recorded session belongs to this run. Pi names a
// session's directory after the directory the run started in, so the names must
// match exactly: a directory whose name merely contains this one is another run.
func SameSession(directoryName, cwdName string) bool {
	return directoryName == cwdName
}

func orUnknown(value string) string {
	if value == "" {
		return "?"
	}
	return value
}

func orModel(model string) string {
	if model == "" {
		return "an unknown model"
	}
	return model
}

func shownExit(code *int) string {
	if code == nil {
		return "none"
	}
	return strconv.Itoa(*code)
}
