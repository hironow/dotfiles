package rules

import (
	"slices"
	"strings"
	"testing"
)

func TestInstallerEvidenceOrder(t *testing.T) {
	const pass1 = `printf 'DOTFILES_INSTALL_PASS1:%s\n' "$DOTFILES_INSTALL_ACCEPTANCE_RUN"`
	const second = "RUN " + installerCall
	text := strings.Replace(installerFixture, pass1+"\n"+second, second+"\n"+pass1, 1)
	if got := installerEvidence(map[string]string{installerDockerfile: text}); len(got) == 0 {
		t.Error("first pass should be recorded before the second call")
	}
}

func TestTmuxKeyFactsAllowUnrelatedCommand(t *testing.T) {
	in := Inputs{tmuxConfPath: tmuxKeyFixture + "set -g history-limit 2000\n"}
	if got := tmuxKeyFacts().Check(in); len(got) != 0 {
		t.Errorf("unrelated option changed key findings: %v", got)
	}
}

func TestScriptFactsAcceptLastASCIIByte(t *testing.T) {
	const comment = "# ascii \x7f\n"
	if got := bootstrapFacts().Check(Inputs{bootstrapPs1: bootstrapFixture + comment}); len(got) != 0 {
		t.Errorf("bootstrap: %v", got)
	}
	if got := powershellASCII(map[string]string{powershellGlob: comment}); len(got) != 0 {
		t.Errorf("PowerShell: %v", got)
	}
}

func TestAptInstallsNoMiseTokenBoundaries(t *testing.T) {
	for _, tc := range []struct {
		text    string
		flagged bool
	}{
		{"apt-get install mise", true},
		{"apt-get installmise mise", true},
		{"apt-get install\nmise --version", false},
		{"apt-get install miser", false},
	} {
		got := aptInstallsNoMise(map[string]string{featureInstall: tc.text})
		if (len(got) != 0) != tc.flagged {
			t.Errorf("%q: flagged = %v, want %v", tc.text, len(got) != 0, tc.flagged)
		}
	}
}

func TestFeatureCommandsDropStandaloneCommentsAndBlankLines(t *testing.T) {
	got := featureCommands("  # notes\n\necho\\\n  done\n")
	if !slices.Equal(got, []string{"echo done"}) {
		t.Errorf("logical commands = %q, want [echo done]", got)
	}
}

func TestFeatureCurlTokenBoundaries(t *testing.T) {
	if runsCurl("curling results") {
		t.Error("curling is a different command name")
	}
	if !curlHasFailFlag("-fs") {
		t.Error("a stand-alone flag cluster contains -f")
	}
	if !hasFlagWithCount("--retry 3", "--retry ") {
		t.Error("a leading counted option should be recognized")
	}
}

func TestFeatureGitFetchesIgnoreUnrelatedContinuation(t *testing.T) {
	text := "retry_git fetch\n\\\n  echo fetch\n"
	if got := featureGitFetchesRetry(map[string]string{featureInstall: text}); len(got) != 0 {
		t.Errorf("the only git fetch uses retry_git: %v", got)
	}
}

func TestRogueScanWarningAtStart(t *testing.T) {
	text := "npm-rogue\nif test \"$rc\" -ne 0; then\n  log_warn scan\nfi"
	if got := rogueScanErrorWarns(map[string]string{doctorScript: text}); len(got) != 0 {
		t.Errorf("detector followed by warning: %v", got)
	}
}

func TestMsysPathConversionNeedsBothSettings(t *testing.T) {
	for _, tc := range []struct {
		name, path, command string
		check               factCheck
	}{
		{"dispatcher", gcSh, "wsl.exe", dispatchersDisableMsys},
		{"task list", diskGcSh, "tasklist /?", tasklistGuarded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := tc.check(map[string]string{tc.path: "MSYS_NO_PATHCONV=1 " + tc.command})
			if len(got) == 0 {
				t.Error("one setting alone should not suffice")
			}
		})
	}
}

func TestOrderInRequiresStrictlyEarlierPosition(t *testing.T) {
	for _, tc := range []struct {
		first, second string
		ordered       bool
	}{
		{"alpha", "beta", true},
		{"alpha", "alp", false},
	} {
		got := orderIn("sample", "alpha beta", tc.first, tc.second)
		if (len(got) == 0) != tc.ordered {
			t.Errorf("%q before %q: findings %v", tc.first, tc.second, got)
		}
	}
}

func TestWatchdogInstallBranchAtStart(t *testing.T) {
	const branch = "if ($Install) {"
	_, body, ok := strings.Cut(watchdogFixture, branch)
	if !ok {
		t.Fatal("expected install branch in fixture")
	}
	if got := watchdogCopiesBeforeRemoving(map[string]string{runnerWatchdogWin: branch + body}); len(got) != 0 {
		t.Errorf("install branch at start: %v", got)
	}
}

func TestRefusedStartWindowIncludesFirstCharacter(t *testing.T) {
	for _, pad := range []int{0, 900} {
		text := strings.Repeat("x", pad) + "autostart last run: Running (0x800710E0)"
		if got := refusedStartExempted(map[string]string{gcStatusScript: text}); len(got) != 0 {
			t.Errorf("label at %d: %v", pad, got)
		}
	}
}
