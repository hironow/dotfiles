package winhost_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
	"github.com/hironow/dotfiles/tools/doctor/internal/winhost"
)

func only(t *testing.T, findings []machine.Finding) report.Line {
	t.Helper()
	if len(findings) != 1 {
		t.Fatalf("got %d findings, want exactly 1: %+v", len(findings), findings)
	}
	return findings[0].Line
}

func TestAMachinePathWithoutSystem32IsAnIncident(t *testing.T) {
	t.Parallel()
	ok := only(t, winhost.MachinePath(`C:\WINDOWS\system32;C:\WINDOWS`))
	if ok.Level != report.OK {
		t.Errorf("a Machine PATH with System32 = %+v, want OK", ok)
	}
	// The real case, seen on this host: the Machine PATH was empty, so every
	// fresh shell was born without powershell.exe, where.exe or reg.exe.
	for _, path := range []string{"", `C:\Users\x\scoop\shims`} {
		broken := winhost.MachinePath(path)
		line := only(t, broken)
		if line.Level != report.Warn {
			t.Errorf("Machine PATH %q = %+v, want WARN", path, line)
		}
		if len(broken[0].Notes) == 0 {
			t.Errorf("Machine PATH %q carries no repair command", path)
		}
	}
	mixedCase := only(t, winhost.MachinePath(`C:\Windows\System32`))
	if mixedCase.Level != report.OK {
		t.Errorf("Windows writes its own case; %+v", mixedCase)
	}
}

func TestThePersistedPathDecidesWhatAFreshSessionCanRun(t *testing.T) {
	t.Parallel()
	persisted := entries(`C:\Users\x\scoop\shims`, `C:\Program Files\Git\usr\bin`, `c:\program files\git\cmd\`)
	cygpath := only(t, winhost.Cygpath(persisted, `C:\Program Files\Git`))
	if cygpath.Level != report.OK {
		t.Errorf("a persisted PATH that reaches usr\\bin = %+v, want OK", cygpath)
	}
	gitCmd := only(t, winhost.GitCmd(persisted, `C:\Program Files\Git`))
	if gitCmd.Level != report.OK {
		t.Errorf("a persisted PATH that reaches Git\\cmd = %+v, want OK", gitCmd)
	}
	withoutGit := winhost.GitCmd(entries(`C:\WINDOWS\system32`, `C:\Program Files\Git\cmd-old`), `C:\Program Files\Git`)
	line := only(t, withoutGit)
	if line.Level != report.Warn || len(withoutGit[0].Notes) == 0 {
		t.Errorf("a persisted PATH without Git\\cmd = %+v, want a WARN with the fix", withoutGit)
	}
	missingCygpath := only(t, winhost.Cygpath(entries(`C:\WINDOWS\system32`), `C:\Program Files\Git`))
	if missingCygpath.Level != report.Warn {
		t.Errorf("a persisted PATH without usr\\bin = %+v, want WARN", missingCygpath)
	}
}

func TestThePersistedPathMayNameALinkToTheGitInUse(t *testing.T) {
	t.Parallel()
	const scoop = `C:\Users\x\scoop\apps\git\`
	throughLink := func(sub string) []winhost.PathEntry {
		return []winhost.PathEntry{{Raw: scoop + `current\` + sub, Resolved: scoop + `2.0\` + sub}}
	}
	for name, c := range map[string]struct {
		check func([]winhost.PathEntry, string) []machine.Finding
		sub   string
	}{
		"win-cygpath": {winhost.Cygpath, `usr\bin`}, "win-git-cmd": {winhost.GitCmd, "cmd"},
	} {
		if line := only(t, c.check(throughLink(c.sub), scoop+`2.0`)); line.Level != report.OK {
			t.Errorf("%s through the link = %+v, want OK", name, line)
		}
		// An update of Git removes 1.0, so the command must not name a version
		// of scoop. Any other install stays where it is.
		for root, lasting := range map[string]string{
			scoop + `2.0`: scoop + `current`, `C:\Scoop\Apps\Git\2.0`: `C:\Scoop\Apps\Git\current`,
			`D:\apps\git`: `D:\apps\git`, `D:\git\2.0`: `D:\git\2.0`, `D:\apps\uv\2.0`: `D:\apps\uv\2.0`, `D:\Git`: `D:\Git`,
		} {
			stale := c.check(entries(scoop+`1.0\`+c.sub), root)
			advice := strings.Join(stale[0].Notes, "\n")
			if only(t, stale).Level != report.Warn || !strings.Contains(advice, `;`+lasting+`\`+c.sub+`'`) {
				t.Errorf("%s of %s = %+v, want a WARN that names %s", name, root, stale, lasting)
			}
		}
	}
}

func TestABareBashMustResolveToGitBashNotToTheWslLauncher(t *testing.T) {
	t.Parallel()
	gitBin := `C:\Program Files\Git\bin`
	cases := []struct {
		name    string
		entries []winhost.PathEntry
		want    report.Level
	}{
		{
			name: "Git\\bin ahead of System32",
			entries: []winhost.PathEntry{
				{Raw: `C:\Program Files\Git\bin`, Resolved: gitBin},
				{Raw: `C:\WINDOWS\system32`},
			},
			want: report.OK,
		},
		{
			name: "System32 first",
			entries: []winhost.PathEntry{
				{Raw: `C:\WINDOWS\system32`},
				{Raw: `C:\Program Files\Git\bin`, Resolved: gitBin},
			},
			want: report.Warn,
		},
		{
			name:    "no Git\\bin at all",
			entries: []winhost.PathEntry{{Raw: `C:\WINDOWS\system32`}},
			want:    report.Warn,
		},
		{
			name:    "no System32 either",
			entries: []winhost.PathEntry{{Raw: `C:\Program Files\Git\bin`, Resolved: gitBin}},
			want:    report.OK,
		},
		{
			name: "Git\\bin on both sides of System32",
			entries: []winhost.PathEntry{
				{Raw: `C:\Program Files\Git\bin`, Resolved: gitBin},
				{Raw: `C:\WINDOWS\system32`},
				{Raw: `C:\Program Files\Git\bin`, Resolved: gitBin},
			},
			want: report.OK,
		},
		{
			name: "System32 on both sides of Git\\bin",
			entries: []winhost.PathEntry{
				{Raw: `C:\WINDOWS\system32`},
				{Raw: `C:\Program Files\Git\bin`, Resolved: gitBin},
				{Raw: `C:\WINDOWS\system32`},
			},
			want: report.Warn,
		},
		{
			name: "another directory ahead of System32",
			entries: []winhost.PathEntry{
				{Raw: `C:\Tools`, Resolved: `C:\Tools`},
				{Raw: `C:\WINDOWS\system32`},
				{Raw: `C:\Program Files\Git\bin`, Resolved: gitBin},
			},
			want: report.Warn,
		},
		{
			name:    "no entries",
			entries: nil,
			want:    report.Warn,
		},
		{
			name: "a scoop junction that resolves to the same directory",
			entries: []winhost.PathEntry{
				{Raw: `C:\Users\x\scoop\apps\git\current\bin`, Resolved: gitBin},
				{Raw: `C:\WINDOWS\System32\`},
			},
			want: report.OK,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			line := only(t, winhost.BashShadow(c.entries, gitBin))
			if line.Level != c.want {
				t.Errorf("bash shadow = %+v, want %s", line, c.want)
			}
		})
	}
}

func TestABashShadowCheckWithoutAKnownGitBinSaysSoInsteadOfPassing(t *testing.T) {
	t.Parallel()
	line := only(t, winhost.BashShadow([]winhost.PathEntry{{Raw: `C:\WINDOWS\system32`}}, ""))
	if line.Level != report.Warn {
		t.Errorf("an unknown Git\\bin = %+v, want a WARN, never a pass", line)
	}
}

func TestTheUvHardeningFileIsWhereWindowsUvActuallyLooks(t *testing.T) {
	t.Parallel()
	present := only(t, winhost.UvHardening(true))
	if present.Level != report.OK {
		t.Errorf("uv.toml present = %+v, want OK", present)
	}
	missing := only(t, winhost.UvHardening(false))
	if missing.Level != report.Warn || !strings.Contains(missing.Detail, "harden-env") {
		t.Errorf("uv.toml missing = %+v, want a WARN with the fix", missing)
	}
}

func TestTheUnixCliesTheHooksShellOutToAreNamedWhenMissing(t *testing.T) {
	t.Parallel()
	both := only(t, winhost.UnixClis(true, true))
	if both.Level != report.OK {
		t.Errorf("jq and shellcheck present = %+v, want OK", both)
	}
	for _, c := range []struct{ jq, shellcheck bool }{{true, false}, {false, true}, {false, false}} {
		line := only(t, winhost.UnixClis(c.jq, c.shellcheck))
		if line.Level != report.Warn || !strings.Contains(line.Detail, "scoop install") {
			t.Errorf("jq=%v shellcheck=%v = %+v, want a WARN with the fix", c.jq, c.shellcheck, line)
		}
	}
}

func TestOnlyAWinGetCopyOfSomethingMiseManagesIsAShadow(t *testing.T) {
	t.Parallel()
	clean := only(t, winhost.WinGetShadow(nil, nil))
	if clean.Level != report.OK {
		t.Errorf("no WinGet links = %+v, want OK", clean)
	}
	notManaged := only(t, winhost.WinGetShadow([]string{"gh"}, []string{"codex", "claude"}))
	if notManaged.Level != report.OK {
		t.Errorf("a WinGet copy of a tool mise does not manage = %+v, want OK", notManaged)
	}
	shadow := only(t, winhost.WinGetShadow([]string{"claude", "gh"}, []string{"codex", "claude"}))
	if shadow.Level != report.Warn || !strings.Contains(shadow.Detail, "claude") {
		t.Fatalf("a WinGet copy of a mise-managed CLI = %+v, want a WARN naming it", shadow)
	}
	if strings.Contains(shadow.Detail, "gh") {
		t.Errorf("detail = %q, want only the shadowed CLI named", shadow.Detail)
	}
}

func TestTheDeployedStateOfThisWindowsHostIsOneLine(t *testing.T) {
	t.Parallel()
	inSync := winhost.Deployed(winhost.ProfileState{
		HasStarshipBlock: true, HasMiseBlock: true, HasCorepackBlock: true, HasJevBlock: true,
	})
	if line := only(t, inSync); line.Level != report.OK {
		t.Errorf("a deployed host = %+v, want OK", line)
	}
	drifted := only(t, winhost.Deployed(winhost.ProfileState{
		HasStarshipBlock: true, HasMiseBlock: true,
		StarshipBeforeMise: true, MiseBlockOutdated: true,
	}))
	if drifted.Level != report.Warn {
		t.Fatalf("a drifted host = %+v, want WARN", drifted)
	}
	for _, want := range []string{"corepack", "starship-before-mise", "mise-activate-outdated", "profile:jev,", "just deploy"} {
		if !strings.Contains(drifted.Detail, want) {
			t.Errorf("detail = %q, want it to name %q", drifted.Detail, want)
		}
	}
}

func TestAnUnclosedBlockIsItsOwnLineAndIsNeverRewritten(t *testing.T) {
	t.Parallel()
	const profile = `C:\Users\x\profile.ps1`
	if findings := winhost.ProfileUnclosed(winhost.ProfileAnswer{Profile: profile}); len(findings) != 0 {
		t.Error("a healthy profile got a line; this check speaks only when it must")
	}
	for name, answer := range map[string]winhost.ProfileAnswer{
		"mise activate": {Profile: profile, MiseUnclosed: true},
		"Jev launchers": {Profile: profile, JevUnclosed: true},
	} {
		line := only(t, winhost.ProfileUnclosed(answer))
		if line.Level != report.Warn || !strings.Contains(line.Detail, profile) || !strings.Contains(line.Detail, name) {
			t.Errorf("an unclosed %s block = %+v, want a WARN naming it and the profile", name, line)
		}
	}
}

// `git pull` alone leaves the functions of the last deploy in the profile, and
// they call a launcher the checkout no longer has.
func TestAnOldJevBlockAsksForADeploy(t *testing.T) {
	t.Parallel()
	for state, want := range map[string]string{
		"current":  "",
		"stale":    "profile:jev-outdated",
		"absent":   "profile:jev ",
		"unclosed": "",
	} {
		facts := completeProfileFacts()
		facts["jev-block"] = state
		answer, unreadable := winhost.ProfileFacts(0, facts)
		if len(unreadable) != 0 {
			t.Fatalf("%s: %+v", state, unreadable)
		}
		if answer.JevUnclosed != (state == "unclosed") {
			t.Errorf("%s: unclosed = %v", state, answer.JevUnclosed)
		}
		line := only(t, winhost.Deployed(answer.State))
		if (line.Level == report.OK) != (want == "") || !strings.Contains(line.Detail, want) {
			t.Errorf("%s = %+v, want %q", state, line, want)
		}
	}
}

func TestLeftoverBlocksInAProfilePwshNeverLoadsAreNamed(t *testing.T) {
	t.Parallel()
	loaded := `C:\Users\x\OneDrive\Documents\PowerShell\Microsoft.PowerShell_profile.ps1`
	legacy := `C:\Users\x\Documents\PowerShell\Microsoft.PowerShell_profile.ps1`
	if findings := winhost.ProfileLegacy(loaded, loaded, true); len(findings) != 0 {
		t.Error("the loaded profile was reported as a leftover")
	}
	if findings := winhost.ProfileLegacy(loaded, legacy, false); len(findings) != 0 {
		t.Error("a legacy profile without managed blocks got a line")
	}
	line := only(t, winhost.ProfileLegacy(loaded, legacy, true))
	if line.Level != report.Warn || !strings.Contains(line.Detail, legacy) {
		t.Errorf("leftovers = %+v, want a WARN naming the legacy profile", line)
	}
}

func TestGitsOwnRootIsFoundFromWhereverGitExeSits(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		`C:\Program Files\Git\cmd\git.exe`:              `C:\Program Files\Git`,
		`C:\Program Files\Git\mingw64\bin\git.exe`:      `C:\Program Files\Git`,
		`C:\Program Files\Git\ucrt64\bin\git.exe`:       `C:\Program Files\Git`,
		`C:\Program Files\Git\usr\bin\git.exe`:          `C:\Program Files\Git`,
		`C:\Users\x\scoop\apps\git\current\cmd\git.exe`: `C:\Users\x\scoop\apps\git\current`,
		`C:\Users\x\scoop\shims\git.exe`:                "",
		// A relative path names no install, whatever its last directories are.
		`mingw64\bin\git.exe`: "",
		`cmd\git.exe`:         "",
		`git.exe`:             "",
		"":                    "",
	}
	for exe, want := range cases {
		if got := winhost.GitRootFrom(exe); got != want {
			t.Errorf("GitRootFrom(%q) = %q, want %q", exe, got, want)
		}
	}
}

func TestAShimsGitStillNamesItsInstallThroughItsExecPath(t *testing.T) {
	t.Parallel()
	// `git --exec-path` answers for the real git, whatever was found on PATH.
	cases := map[string]string{
		"C:/Program Files/Git/mingw64/libexec/git-core\r\n":          `C:\Program Files\Git`,
		"C:/Program Files/Git/ucrt64/libexec/git-core\n":             `C:\Program Files\Git`,
		"C:/Program Files (x86)/Git/mingw32/libexec/git-core":        `C:\Program Files (x86)\Git`,
		`C:\Users\x\scoop\apps\git\current\mingw64\libexec\git-core`: `C:\Users\x\scoop\apps\git\current`,
		"/usr/lib/git-core":           "",
		"mingw64/libexec/git-core":    "",
		"C:/Git/mingw64/share/things": "",
		"":                            "",
	}
	for execPath, want := range cases {
		if got := winhost.GitRootFromExecPath(execPath); got != want {
			t.Errorf("GitRootFromExecPath(%q) = %q, want %q", execPath, got, want)
		}
	}
}

func TestAPersistedPathIsSplitTheWayWindowsReadsIt(t *testing.T) {
	t.Parallel()
	got := winhost.SplitPath(`C:\WINDOWS\system32;;C:\Program Files\Git\cmd;`)
	want := []string{`C:\WINDOWS\system32`, `C:\Program Files\Git\cmd`}
	if len(got) != len(want) {
		t.Fatalf("SplitPath() = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("entry %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestWithoutAGitInstallTheWindowsPathChecksSaySoInsteadOfNothing(t *testing.T) {
	t.Parallel()
	if findings := winhost.GitInstall(`C:\Program Files\Git\cmd\git.exe`, `C:\Program Files\Git`); len(findings) != 0 {
		t.Errorf("a resolved install = %+v, want no line of its own", findings)
	}
	missing := only(t, winhost.GitInstall("", ""))
	if missing.Level != report.Warn || missing.Name != "win-git-install" ||
		!strings.Contains(missing.Detail, "not on PATH") {
		t.Errorf("no git at all = %+v, want one WARN that says so", missing)
	}
	shim := `C:\Users\x\scoop\shims\git.exe`
	unknown := only(t, winhost.GitInstall(shim, ""))
	if unknown.Level != report.Warn || unknown.Name != "win-git-install" {
		t.Fatalf("a git of an unknown install = %+v, want one WARN", unknown)
	}
	if !strings.Contains(unknown.Detail, shim) || strings.Contains(unknown.Detail, "not on PATH") {
		t.Errorf("detail = %q, want it to name the git that was found, not to deny it", unknown.Detail)
	}
}

// completeProfileFacts is what scripts/ps_profile_facts.sh answers on a host
// whose profile deploy wrote.
func completeProfileFacts() map[string]string {
	return map[string]string{
		"profile":              `C:\Users\x\profile.ps1`,
		"legacy":               `C:\Users\x\Documents\profile.ps1`,
		"block-init":           "yes",
		"block-activate":       "yes",
		"block-corepack":       "yes",
		"starship-before-mise": "no",
		"mise-block":           "current",
		"jev-block":            "current",
		"legacy-blocks":        "no",
	}
}

func TestAProfileMarkerProblemNeverReportsASuccessfulDeploy(t *testing.T) {
	t.Parallel()
	facts := completeProfileFacts()
	facts["marker-error"] = "old.ps1:2: repair this line"
	_, warnings := winhost.ProfileFacts(0, facts)
	line := only(t, warnings)
	if line.Level != report.Warn || line.Name != "win-profile-marker" || !strings.Contains(line.Detail, facts["marker-error"]) {
		t.Errorf("marker diagnostic = %+v", line)
	}
}

func TestProfileFactsThatNeverArrivedClaimNothingAboutTheBlocks(t *testing.T) {
	t.Parallel()
	answer, findings := winhost.ProfileFacts(127, map[string]string{})
	line := only(t, findings)
	if line.Level != report.Warn || line.Name != "win-profile-facts" {
		t.Fatalf("a reader that did not run = %+v, want one WARN", line)
	}
	if strings.Contains(line.Detail, "profile:init") {
		t.Errorf("the line claims a missing block it never read: %q", line.Detail)
	}
	if answer.State.HasStarshipBlock || answer.Profile != "" {
		t.Errorf("an unreadable answer = %+v, want the zero answer", answer)
	}
}

func TestProfileFactsMissingOneFactAreUnreadableToo(t *testing.T) {
	t.Parallel()
	facts := completeProfileFacts()
	delete(facts, "mise-block")
	_, findings := winhost.ProfileFacts(0, facts)
	line := only(t, findings)
	if !strings.Contains(line.Detail, "mise-block") {
		t.Errorf("the line = %q, want it to name the missing fact", line.Detail)
	}
}

func TestCompleteProfileFactsAreJudgedWithoutAWarningOfTheirOwn(t *testing.T) {
	t.Parallel()
	answer, findings := winhost.ProfileFacts(0, completeProfileFacts())
	if len(findings) != 0 {
		t.Fatalf("a complete answer = %+v, want no line of its own", findings)
	}
	if !answer.State.HasMiseBlock || answer.MiseUnclosed || answer.LegacyHasBlocks {
		t.Errorf("the answer = %+v, want the facts as read", answer)
	}
	if line := only(t, winhost.Deployed(answer.State)); line.Level != report.OK {
		t.Errorf("a deployed host = %+v, want OK", line)
	}
}
