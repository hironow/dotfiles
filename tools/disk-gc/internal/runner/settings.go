// Package runner decides what a sweep of a GitHub Actions runner deletes. It
// reads nothing: the caller passes what the machine says, and the time.
package runner

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	varRetention  = "RUNNER_GC_RETENTION"
	varKeepTag    = "RUNNER_GC_KEEP_TAG_PREFIX"
	varLogDays    = "RUNNER_GC_DIAG_DAYS"
	varKeepSeries = "RUNNER_GC_TOOLCACHE_KEEP"
	varJournal    = "RUNNER_GC_JOURNAL_MAX"
	varPodmanOnly = "RUNNER_GC_PODMAN_ONLY"
	varDockerOnly = "RUNNER_GC_DOCKER_ONLY"
	varDryRun     = "RUNNER_GC_DRY_RUN"
	varForce      = "RUNNER_GC_FORCE"
	varInstall    = "RUNNER_GC_ROOT"
	varAllowBusy  = "RUNNER_GC_ALLOW_BUSY"
	varRepository = "GITHUB_REPOSITORY"
	varWorkspace  = "RUNNER_WORKSPACE"
	varCheckout   = "GITHUB_WORKSPACE"
)

// Variables names the environment that ReadSettings reads.
func Variables() []string {
	return []string{
		varRetention, varKeepTag, varLogDays, varKeepSeries, varJournal, varPodmanOnly, varDockerOnly,
		varDryRun, varForce, varInstall, varAllowBusy, varRepository, varWorkspace, varCheckout,
	}
}

// Settings is what one sweep was asked to do.
type Settings struct {
	Retention     time.Duration
	KeepTagPrefix string
	LogAge        time.Duration
	KeepSeries    int
	JournalMax    string
	PodmanOnly    bool
	DryRun        bool
	// Force lets the Podman stage, and no other, go on under a job.
	Force bool
	// JobEnd says that the hook at the end of a job started the sweep.
	JobEnd bool
	// Install limits the sweep to one install.
	Install string
	// AllowBusy says that no job uses the workspaces of Install.
	AllowBusy bool
	// Finished is the workspace of the job that ended, which the sweep stamps.
	Finished string
	// Live holds the paths that the job of this process works in.
	Live []string
}

// SweepsTheDistro says whether this sweep takes in the runner that a machine
// of this system keeps in a WSL distro. Only a sweep that a person starts
// does: the hook at the end of a job would wake and sweep the distro at every
// job, beside the hourly timer the distro has of its own, and a sweep held to
// one install must not reach the runner of another machine.
func (s Settings) SweepsTheDistro(goos string) bool {
	return HasDistro(goos) && !s.JobEnd && s.Install == ""
}

// ExitCodeOfAMistake is the exit code for settings that cannot be read. That of
// a hook decides whether the job failed, so there it is no error.
func (s Settings) ExitCodeOfAMistake() int {
	if s.JobEnd {
		return 0
	}
	return 2
}

// ReadSettings reads the arguments and the environment. A value that cannot be
// read is an error, so that a typing mistake deletes nothing. JobEnd and
// Finished are set in any case.
func ReadSettings(args []string, env map[string]string, now time.Time) (Settings, error) {
	s := Settings{
		KeepTagPrefix: cmp.Or(env[varKeepTag], defaultKeepTag),
		JournalMax:    cmp.Or(env[varJournal], "200M"),
		PodmanOnly:    podmanOnly(env),
		DryRun:        env[varDryRun] == "1",
		Force:         env[varForce] == "1",
		JobEnd:        slices.Contains(args, "--job-end"),
		Install:       env[varInstall],
	}
	s.AllowBusy = s.Install != "" && env[varAllowBusy] == "1"
	if len(args) > 1 || len(args) == 1 && !s.JobEnd {
		return s, fmt.Errorf("unknown arguments %q", args)
	}
	if s.JobEnd && !s.DryRun {
		s.Finished = workspaceName(env[varRepository][strings.LastIndexByte(env[varRepository], '/')+1:])
	}
	for _, live := range []string{env[varWorkspace], env[varCheckout]} {
		if live != "" {
			s.Live = append(s.Live, live)
		}
	}
	var err error
	if s.Retention, err = readRetention(cmp.Or(env[varRetention], defaultRetention), now); err != nil {
		return s, err
	}
	days, err := readCount(varLogDays, cmp.Or(env[varLogDays], "7"))
	if err != nil {
		return s, err
	}
	s.LogAge = time.Duration(days) * 24 * time.Hour
	s.KeepSeries, err = readCount(varKeepSeries, cmp.Or(env[varKeepSeries], "5"))
	return s, err
}

// readRetention reads a whole number with the unit s, m, h or d; without a
// unit it counts seconds. One that reaches back before 1970 is a mistake.
func readRetention(text string, now time.Time) (time.Duration, error) {
	digits, unit := text, time.Second
	if text != "" {
		switch text[len(text)-1] {
		case 's':
			digits = text[:len(text)-1]
		case 'm':
			digits, unit = text[:len(text)-1], time.Minute
		case 'h':
			digits, unit = text[:len(text)-1], time.Hour
		case 'd':
			digits, unit = text[:len(text)-1], 24*time.Hour
		}
	}
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return 0, fmt.Errorf("%s=%q is not a whole number with s, m, h or d", varRetention, text)
	}
	count, err := strconv.ParseInt(digits, 10, 64)
	if err != nil || count > now.Unix()/int64(unit/time.Second) || now.Unix() < 0 {
		return 0, fmt.Errorf("%s=%q reaches back before 1970", varRetention, text)
	}
	return time.Duration(count) * unit, nil
}

// readCount reads a number of days or of series.
func readCount(name, text string) (int, error) {
	const most = 36500
	count, err := strconv.ParseUint(text, 10, 32)
	if err != nil || count > most {
		return 0, fmt.Errorf("%s=%q is not a whole number up to %d", name, text, most)
	}
	return int(count), nil
}
