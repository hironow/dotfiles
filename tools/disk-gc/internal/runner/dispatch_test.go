package runner

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/cleanup"
)

func TestTheLinuxSideGetsWhatWasSetForBoth(t *testing.T) {
	env := map[string]string{
		"RUNNER_GC_RETENTION": "90m", "RUNNER_GC_DRY_RUN": "1", "RUNNER_GC_DIAG_DAYS": "",
		// A folder of Windows, and a job of Windows, mean nothing there.
		"RUNNER_GC_ROOT": `D:\runner`, "RUNNER_GC_ALLOW_BUSY": "1", "GITHUB_REPOSITORY": "o/r", "RUNNER_WORKSPACE": `D:\w`,
	}
	got := LinuxArgs("Ubuntu", `C:\repo\output\disk-gc-linux`, env)
	want := []string{
		"-d", "Ubuntu", "-u", "root", "-e", "env", "RUNNER_GC_RETENTION=90m", "RUNNER_GC_DRY_RUN=1",
		"sh", "-c", `exec "$(wslpath -u "$0")" runner`, "C:/repo/output/disk-gc-linux",
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	if got := strings.Join(LinuxArgs("Ubuntu", "x", nil), " "); strings.Contains(got, "RUNNER_GC") {
		t.Errorf("without a setting: %s", got)
	}
}

// Podman keeps the images of each user apart, so the sweep of root looks into
// the Podman of the runner's user as that user.
func TestTheSweepOfAnotherUserReachesOnlyTheirPodman(t *testing.T) {
	got := strings.Join(PodmanArgsFor("ci", 1001, "/home/ci", "/usr/local/bin/disk-gc"), " ")
	want := "-u ci -- env -u CONTAINER_HOST -u CONTAINER_CONNECTION HOME=/home/ci XDG_RUNTIME_DIR=/run/user/1001" +
		" RUNNER_GC_PODMAN_ONLY=1 /usr/local/bin/disk-gc runner"
	if got != want {
		t.Errorf("%s", got)
	}
}

func TestRootAsksEachOtherOwnerOnce(t *testing.T) {
	owners := []int{1001, 0, 1000, 1001}
	if got := OtherOwners(0, owners); !slices.Equal(got, []int{1000, 1001}) {
		t.Errorf("root: %v", got)
	}
	if got := OtherOwners(1000, owners); len(got) != 0 {
		t.Errorf("a user: %v", got)
	}
	if !slices.Equal(owners, []int{1001, 0, 1000, 1001}) {
		t.Errorf("the list was changed: %v", owners)
	}
}

func TestOnlyRootHasSystemCommands(t *testing.T) {
	s := Settings{JournalMax: "50M"}
	var got []string
	for _, command := range s.SystemCommands(0) {
		got = append(got, strings.Join(command, " "))
	}
	if !slices.Equal(got, []string{"apt-get clean", "journalctl --vacuum-size=50M", "fstrim /"}) {
		t.Errorf("root: %q", got)
	}
	if got := s.SystemCommands(1000); len(got) != 0 {
		t.Errorf("a user: %q", got)
	}
}

func TestAJobOrADoubtSkipsASweepThatIsNotForced(t *testing.T) {
	for check, want := range map[cleanup.JobCheck]bool{cleanup.Idle: false, cleanup.Busy: true, cleanup.Unknown: true} {
		if got := (Settings{DryRun: true}).Skips(check); got != want {
			t.Errorf("%s: %v", check, got)
		}
		if (Settings{Force: true}).Skips(check) {
			t.Errorf("%s: forced, and skipped", check)
		}
	}
}

func TestPodmanGoesOnUnderAJobOnlyWhenItIsForcedOrDeletesNothing(t *testing.T) {
	if (Settings{}).PodmanIgnoresJobs() || !(Settings{Force: true}).PodmanIgnoresJobs() || !(Settings{DryRun: true}).PodmanIgnoresJobs() {
		t.Error("the check for a job")
	}
}

func TestAUserSweepsTheirOwnInstallsAndRootAll(t *testing.T) {
	for _, c := range []struct {
		user, owner int
		want        bool
	}{{0, 0, true}, {0, 1000, true}, {1000, 1000, true}, {1000, 0, false}, {1000, 1001, false}, {-1, -1, true}} {
		if got := MaySweep(c.user, c.owner); got != c.want {
			t.Errorf("user %d, install of %d: %v", c.user, c.owner, got)
		}
	}
}

// The hook at the end of a job runs in the time of that job, which has a limit.
func TestOnlyTheSweepAtTheEndOfAJobRunsOutOfTime(t *testing.T) {
	const day = 24 * time.Hour
	for name, c := range map[string]struct {
		settings Settings
		running  time.Duration
		want     bool
	}{
		"at the start":              {Settings{JobEnd: true}, 0, false},
		"just before a minute":      {Settings{JobEnd: true}, time.Minute - time.Nanosecond, false},
		"after a minute":            {Settings{JobEnd: true}, time.Minute, true},
		"after a minute, forced":    {Settings{JobEnd: true, Force: true, AllowBusy: true}, time.Minute, true},
		"a dry run deletes nothing": {Settings{JobEnd: true, DryRun: true}, day, false},
		"the timer, or a person":    {Settings{}, day, false},
	} {
		if got := c.settings.OutOfTime(c.running); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
