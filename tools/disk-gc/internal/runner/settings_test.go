package runner

import (
	"slices"
	"strings"
	"testing"
	"time"
)

var now = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC) // 1893456000

func read(t *testing.T, env map[string]string, args ...string) Settings {
	t.Helper()
	settings, err := ReadSettings(args, env, now)
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func TestARetentionReadsTheSameForEveryStage(t *testing.T) {
	for text, want := range map[string]time.Duration{
		"":            2 * time.Hour,
		"2h":          2 * time.Hour,
		"90m":         90 * time.Minute,
		"7d":          7 * 24 * time.Hour,
		"90s":         90 * time.Second,
		"7200":        2 * time.Hour,
		"08h":         8 * time.Hour,
		"000120m":     2 * time.Hour,
		"0001d":       24 * time.Hour,
		"0":           0,
		"000s":        0,
		"1893456000s": 1893456000 * time.Second, // back to 1970
		"21915d":      21915 * 24 * time.Hour,
	} {
		if got := read(t, map[string]string{"RUNNER_GC_RETENTION": text}).Retention; got != want {
			t.Errorf("%q reads as %v, want %v", text, got, want)
		}
	}
}

func TestARetentionThatCannotBeReadStopsTheSweep(t *testing.T) {
	for _, text := range []string{
		"1893456001s", "21916d", "5124095576030431h", "1152921504606846976d", strings.Repeat("9", 100) + "s",
		"-1h", "+1h", "2 h", "7200s\n", "h", "2w", "1.5h", "２h", "2H",
	} {
		if got, err := ReadSettings(nil, map[string]string{"RUNNER_GC_RETENTION": text}, now); err == nil {
			t.Errorf("%q reads as %v", text, got.Retention)
		}
	}
	if _, err := ReadSettings(nil, nil, time.Unix(-1, 0)); err == nil {
		t.Error("a clock before 1970 was accepted")
	}
	if _, err := ReadSettings(nil, map[string]string{"RUNNER_GC_RETENTION": "0"}, time.Unix(0, 0)); err != nil {
		t.Errorf("the first second of 1970: %v", err)
	}
}

func TestSettingsComeFromTheEnvironment(t *testing.T) {
	if got := read(t, nil); got.KeepTagPrefix != "keep/" || got.LogAge != 7*24*time.Hour || got.KeepSeries != 5 || got.JournalMax != "200M" ||
		got.PodmanOnly || got.DryRun || got.Force || got.JobEnd || got.Install != "" || got.AllowBusy {
		t.Errorf("defaults: %+v", got)
	}
	got := read(t, map[string]string{
		"RUNNER_GC_KEEP_TAG_PREFIX": "mine/", "RUNNER_GC_DIAG_DAYS": "3", "RUNNER_GC_TOOLCACHE_KEEP": "2",
		"RUNNER_GC_JOURNAL_MAX": "1G", "RUNNER_GC_DRY_RUN": "1", "RUNNER_GC_FORCE": "1", "RUNNER_GC_PODMAN_ONLY": "1",
		"RUNNER_GC_ROOT": "/r", "RUNNER_GC_ALLOW_BUSY": "1",
	})
	if got.KeepTagPrefix != "mine/" || got.LogAge != 3*24*time.Hour || got.KeepSeries != 2 || got.JournalMax != "1G" ||
		!got.PodmanOnly || !got.DryRun || !got.Force || got.Install != "/r" || !got.AllowBusy {
		t.Errorf("%+v", got)
	}
	if !read(t, map[string]string{"RUNNER_GC_DOCKER_ONLY": "1"}).PodmanOnly {
		t.Error("the old name of PODMAN_ONLY does not limit the sweep")
	}
	if read(t, map[string]string{"RUNNER_GC_ALLOW_BUSY": "1"}).AllowBusy {
		t.Error("ALLOW_BUSY works without naming the install")
	}
	for _, name := range []string{"RUNNER_GC_DIAG_DAYS", "RUNNER_GC_TOOLCACHE_KEEP"} {
		read(t, map[string]string{name: "36500"})
		for _, text := range []string{"x", "-1", "1.5", "36501", strings.Repeat("9", 30)} {
			if _, err := ReadSettings(nil, map[string]string{name: text}, now); err == nil {
				t.Errorf("%s=%q was accepted", name, text)
			}
		}
	}
}

func TestOnlyTheHookSaysThatAJobEnded(t *testing.T) {
	env := map[string]string{"GITHUB_REPOSITORY": "owner/repo"}
	if got := read(t, env, "--job-end"); !got.JobEnd || got.Finished != "repo" {
		t.Errorf("%+v", got)
	}
	if got := read(t, env); got.JobEnd || got.Finished != "" {
		t.Errorf("without the hook: %+v", got)
	}
	for _, repository := range []string{"", "owner/..", "owner/.", "owner/", "owner/_tool"} {
		if got := read(t, map[string]string{"GITHUB_REPOSITORY": repository}, "--job-end"); got.Finished != "" {
			t.Errorf("%q names the workspace %q", repository, got.Finished)
		}
	}
	for _, args := range [][]string{{"--force"}, {"--job-end", "--job-end"}, {""}} {
		if _, err := ReadSettings(args, nil, now); err == nil {
			t.Errorf("%q was accepted", args)
		}
	}
	mistake := map[string]string{"RUNNER_GC_RETENTION": "x", "GITHUB_REPOSITORY": "owner/repo"}
	if got, err := ReadSettings([]string{"--job-end"}, mistake, now); err == nil || got.ExitCodeOfAMistake() != 0 || got.Finished != "repo" {
		t.Errorf("a hook with a wrong setting would fail the job, or lose the stamp: %+v", got)
	}
	if got, err := ReadSettings(nil, mistake, now); err == nil || got.ExitCodeOfAMistake() != 2 {
		t.Errorf("a wrong setting is no error: %+v", got)
	}
	env["RUNNER_GC_DRY_RUN"] = "1"
	if got := read(t, env, "--job-end"); got.Finished != "" {
		t.Errorf("a dry run would stamp %q", got.Finished)
	}
}

func TestVariablesNameEverythingThatIsRead(t *testing.T) {
	for _, name := range []string{"RUNNER_GC_RETENTION", "RUNNER_GC_ROOT", "GITHUB_REPOSITORY", "RUNNER_WORKSPACE", "GITHUB_WORKSPACE"} {
		if !slices.Contains(Variables(), name) {
			t.Errorf("%s is missing", name)
		}
	}
	if got := read(t, map[string]string{"RUNNER_WORKSPACE": "/w/repo", "GITHUB_WORKSPACE": "/w/repo/repo"}).Live; !slices.Equal(got, []string{"/w/repo", "/w/repo/repo"}) {
		t.Errorf("live: %q", got)
	}
	if got := read(t, nil).Live; len(got) != 0 {
		t.Errorf("live: %q", got)
	}
}

// The hook at the end of a job would wake the distro and sweep it again at
// every job, beside the hourly timer the distro has of its own, and a sweep
// held to one install must not reach the runner of another machine.
func TestOnlyASweepThatAPersonStartsTakesInTheDistro(t *testing.T) {
	var person Settings
	if !person.SweepsTheDistro("windows") {
		t.Error("windows: the distro is left out")
	}
	for _, goos := range []string{"linux", "darwin"} {
		if person.SweepsTheDistro(goos) {
			t.Errorf("%s: a distro of its own", goos)
		}
	}
	for name, settings := range map[string]Settings{
		"the end of a job": {JobEnd: true},
		"one install":      {Install: "C:/actions-runner"},
	} {
		if settings.SweepsTheDistro("windows") {
			t.Errorf("%s: the distro is taken in", name)
		}
	}
}
