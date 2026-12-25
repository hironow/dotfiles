package winhost_test

import (
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/winhost"
)

func said(text string) machine.Answer { return machine.Answer{Found: true, Stdout: text} }

const profileText = "profile=p\nlegacy=l\nblock-init=yes\nblock-activate=yes\nblock-corepack=yes\n" +
	"starship-before-mise=no\nmise-block=current\njev-block=current\nlegacy-blocks=no\n"

// deployed is a Windows host with nothing to warn about.
func deployed() winhost.Facts {
	const git = `C:\Program Files\Git`
	return winhost.Facts{
		PersistedPath: said(`C:\x;` + git + `\usr\bin;` + git + `\cmd` + "\r\n"),
		MachinePath:   said(git + `\bin;C:\Windows\System32` + "\r\n"),
		PathEntries: []winhost.PathEntry{
			{Raw: git + `\bin`, Resolved: git + `\bin`}, {Raw: `C:\Windows\System32`, Resolved: `C:\Windows\System32`},
		},
		Git:              git + `\cmd\git.exe`,
		Wsl:              machine.WslProbe{Listed: true, Roots: []machine.DistroRoot{{Distro: "Ubuntu", Mount: "ext4 rw"}}},
		Profile:          said(profileText),
		MiseConfigInSync: true,
		AppData:          `C:\a`, UvToml: true, Jq: true, Shellcheck: true,
		WinGetShims: []string{"claude.exe", "ffmpeg.exe"},
		MiseWhich:   map[string]machine.Answer{"codex": said("/x"), "claude": {Found: true, ExitCode: 1}},
	}
}

// levels are the levels of a report, as `name LEVEL`.
func levels(findings []machine.Finding) []string {
	var out []string
	for _, finding := range findings {
		out = append(out, finding.Line.Name+" "+finding.Line.Level.String())
	}
	return out
}

func TestEveryCheckOfAWindowsHostSpeaksOnceAndInOrder(t *testing.T) {
	t.Parallel()
	want := []string{
		"win-machine-path OK", "win-cygpath OK", "win-git-cmd OK", "win-bash-shadow OK", "wsl-ext4-Ubuntu OK",
		"win-deploy OK", "win-uv-hardening OK", "win-clis OK", "winget-shadow OK",
	}
	if got := levels(winhost.Report(deployed())); !slices.Equal(got, want) {
		t.Errorf("report = %q\nwant     %q", got, want)
	}
}

func TestOneBrokenFactChangesOneLine(t *testing.T) {
	t.Parallel()
	cases := map[string]struct {
		breakIt func(*winhost.Facts)
		want    string
	}{
		"no usr/bin":          {func(f *winhost.Facts) { f.PersistedPath = said(`C:\Program Files\Git\cmd`) }, "win-cygpath WARN"},
		"no cmd":              {func(f *winhost.Facts) { f.PersistedPath = said(`C:\Program Files\Git\usr\bin`) }, "win-git-cmd WARN"},
		"System32 first":      {func(f *winhost.Facts) { slices.Reverse(f.PathEntries) }, "win-bash-shadow WARN"},
		"no uv.toml":          {func(f *winhost.Facts) { f.UvToml = false }, "win-uv-hardening WARN"},
		"no APPDATA":          {func(f *winhost.Facts) { f.AppData = "" }, "win-uv-hardening WARN"},
		"a shadow":            {func(f *winhost.Facts) { f.MiseWhich["claude"] = said("/x") }, "winget-shadow WARN"},
		"a shadow, no suffix": {func(f *winhost.Facts) { f.WinGetShims = []string{"codex"} }, "winget-shadow WARN"},
		"another mise config": {func(f *winhost.Facts) { f.MiseConfigInSync = false }, "win-deploy WARN"},
		"no profile answer":   {func(f *winhost.Facts) { f.Profile.ExitCode = 3 }, "win-profile-facts WARN"},
	}
	healthy := levels(winhost.Report(deployed()))
	for name, c := range cases {
		facts := deployed()
		c.breakIt(&facts)
		var changed []string
		for _, line := range levels(winhost.Report(facts)) {
			if !slices.Contains(healthy, line) {
				changed = append(changed, line)
			}
		}
		if !slices.Equal(changed, []string{c.want}) {
			t.Errorf("%s: changed = %q, want only %q", name, changed, c.want)
		}
	}
}

func TestAProfileMayHaveMoreThanOneProblem(t *testing.T) {
	t.Parallel()
	script := said("profile=p\r\nlegacy=l\r\nblock-init=yes\r\nblock-activate=yes\r\nblock-corepack=yes\r\n" +
		"starship-before-mise=no\r\nmise-block=unclosed\r\njev-block=unclosed\r\nlegacy-blocks=yes\r\n")
	want := []string{"win-deploy OK", "win-profile-mise-unclosed WARN", "win-profile-jev-unclosed WARN", "win-profile-legacy WARN"}
	if got := levels(winhost.Profile(script, true)); !slices.Equal(got, want) {
		t.Errorf("profile = %q, want %q", got, want)
	}
}

func TestAGitBehindAShimIsFoundByWhatItSaysItself(t *testing.T) {
	t.Parallel()
	facts := deployed()
	facts.Git = `C:\Users\x\scoop\shims\git.exe`
	facts.GitExecPath = said("C:/Program Files/Git/mingw64/libexec/git-core\n")
	if got, want := levels(winhost.Report(facts)), levels(winhost.Report(deployed())); !slices.Equal(got, want) {
		t.Errorf("report = %q, want that of the install behind the shim", got)
	}
	facts.GitExecPath = machine.Answer{Found: true, ExitCode: 1}
	got := levels(winhost.Report(facts))
	if !slices.Contains(got, "win-git-install WARN") || slices.Contains(got, "win-cygpath OK") {
		t.Errorf("report = %q, want one line about the unknown install and no other about git", got)
	}
}

func TestPowerShellAndThePathItPrints(t *testing.T) {
	t.Parallel()
	for root, want := range map[string]string{
		`D:\Win`: `D:\Win\System32\WindowsPowerShell\v1.0\powershell.exe`,
		"":       `C:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`,
	} {
		if got := winhost.PowerShell(root); got != want {
			t.Errorf("PowerShell(%q) = %q, want %q", root, got, want)
		}
	}
	if got := winhost.Entries(said("C:\\a;;C:\\b\r\n")); !slices.Equal(got, []string{`C:\a`, `C:\b`}) {
		t.Errorf("Entries() = %q", got)
	}
}
