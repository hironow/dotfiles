package winhost_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
	"github.com/hironow/dotfiles/tools/doctor/internal/winhost"
)

func said(text string) machine.Answer { return machine.Answer{Found: true, Stdout: text} }

const profileText = "profile=p\nlegacy=l\nblock-init=yes\nblock-activate=yes\nblock-corepack=yes\n" +
	"starship-before-mise=no\nmise-block=current\njev-block=current\nlegacy-blocks=no\n"

const (
	miseJust  = `C:\Users\x\AppData\Local\mise\shims\just.exe`
	scoopJust = `C:\Users\x\Scoop\shims\just.exe`
	ownJust   = `C:\Users\x\.local\bin\just.exe`
)

// entries are those of a PATH that names no link.
func entries(places ...string) []winhost.PathEntry {
	var out []winhost.PathEntry
	for _, place := range places {
		out = append(out, winhost.PathEntry{Raw: place, Resolved: place})
	}
	return out
}

// deployed is a Windows host with nothing to warn about.
func deployed() winhost.Facts {
	const git = `C:\Program Files\Git`
	return winhost.Facts{
		PersistedPath: entries(`C:\x`, git+`\usr\bin`, git+`\cmd`),
		MachinePath:   said(git + `\bin;C:\Windows\System32` + "\r\n"),
		PathEntries:   entries(git+`\bin`, `C:\Windows\System32`),
		Git:           git + `\cmd\git.exe`,
		GitRoot:       git,
		Wsl:           machine.WslProbe{Listed: true, Roots: []machine.DistroRoot{{Distro: "Ubuntu", Mount: "ext4 rw"}}},
		Profile:       said(profileText),
		AppData:       `C:\a`, UvToml: true, Jq: true, Shellcheck: true,
		Justfile: "# x\r\nset minimum-version := \"1.59.0\"\r\n",
		Justs: []winhost.JustCopy{
			{Place: miseJust, Version: said("just 1.60.0\n")}, {Place: scoopJust, Version: said("just 1.59.0\n")},
		},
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
		"win-deploy OK", "win-uv-hardening OK", "win-clis OK", "win-just OK", "winget-shadow OK",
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
		"no usr/bin":             {func(f *winhost.Facts) { f.PersistedPath = entries(`C:\Program Files\Git\cmd`) }, "win-cygpath WARN"},
		"no cmd":                 {func(f *winhost.Facts) { f.PersistedPath = entries(`C:\Program Files\Git\usr\bin`) }, "win-git-cmd WARN"},
		"System32 first":         {func(f *winhost.Facts) { slices.Reverse(f.PathEntries) }, "win-bash-shadow WARN"},
		"no uv.toml":             {func(f *winhost.Facts) { f.UvToml = false }, "win-uv-hardening WARN"},
		"no APPDATA":             {func(f *winhost.Facts) { f.AppData = "" }, "win-uv-hardening WARN"},
		"a shadow":               {func(f *winhost.Facts) { f.MiseWhich["claude"] = said("/x") }, "winget-shadow WARN"},
		"a shadow, no suffix":    {func(f *winhost.Facts) { f.WinGetShims = []string{"codex"} }, "winget-shadow WARN"},
		"a shadow, capitals":     {func(f *winhost.Facts) { f.WinGetShims = []string{"Codex.EXE"} }, "winget-shadow WARN"},
		"no profile answer":      {func(f *winhost.Facts) { f.Profile.ExitCode = 3 }, "win-profile-facts WARN"},
		"an old just":            {func(f *winhost.Facts) { f.Justs[1].Version = said("just 1.58.0") }, "win-just WARN"},
		"a just without version": {func(f *winhost.Facts) { f.Justs[0].Version.ExitCode = 1 }, "win-just WARN"},
		"no justfile":            {func(f *winhost.Facts) { f.Justfile = "" }, "win-just WARN"},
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

func TestEveryJustThatTheJustfileTurnsAwayIsNamedWithItsRemedy(t *testing.T) {
	t.Parallel()
	const scoopRemedy, otherRemedy = "scoop update just", "update or remove"
	copyOf := func(place, version string) winhost.JustCopy {
		return winhost.JustCopy{Place: place, Version: said("just " + version)}
	}
	for name, c := range map[string]struct {
		copies    []winhost.JustCopy
		has, not  []string
		remedies  []string
		otherwise []string
	}{
		"scoop's": {
			copies:   []winhost.JustCopy{copyOf(miseJust, "1.60.0"), copyOf(scoopJust, "1.58.0")},
			has:      []string{"1.59.0", scoopJust + " (1.58.0)"},
			not:      []string{miseJust},
			remedies: []string{scoopRemedy}, otherwise: []string{otherRemedy},
		},
		"another": {
			copies:   []winhost.JustCopy{copyOf(scoopJust, "1.59.0"), copyOf(ownJust, "1.9.0")},
			has:      []string{ownJust + " (1.9.0)"},
			not:      []string{scoopJust},
			remedies: []string{otherRemedy}, otherwise: []string{scoopRemedy},
		},
		"both, and one that does not answer": {
			copies: []winhost.JustCopy{
				copyOf(scoopJust, "1.58.0"), copyOf(ownJust, "1.52.0"), {Place: miseJust, Version: machine.Answer{Found: true, ExitCode: 1}},
			},
			has:      []string{scoopJust + " (1.58.0), " + ownJust + " (1.52.0), " + miseJust + " (no version)"},
			remedies: []string{scoopRemedy, otherRemedy},
		},
	} {
		facts := deployed()
		facts.Justs = c.copies
		findings := facts.Just()
		if len(findings) != 1 || findings[0].Line.Level != report.Warn {
			t.Errorf("%s: %+v, want one WARN", name, findings)
			continue
		}
		detail, notes := findings[0].Line.Detail, strings.Join(findings[0].Notes, "\n")
		for _, want := range c.has {
			if !strings.Contains(detail, want) {
				t.Errorf("%s: %q, want %q in it", name, detail, want)
			}
		}
		for _, other := range c.not {
			if strings.Contains(detail, other) {
				t.Errorf("%s: %q names %q, which is new enough", name, detail, other)
			}
		}
		for _, want := range c.remedies {
			if !strings.Contains(notes, want) {
				t.Errorf("%s: notes = %q, want %q in them", name, notes, want)
			}
		}
		for _, other := range c.otherwise {
			if strings.Contains(notes, other) {
				t.Errorf("%s: notes = %q, want no %q", name, notes, other)
			}
		}
	}
}

func TestAMissingJustGetsNoSecondLine(t *testing.T) {
	t.Parallel()
	facts := deployed()
	facts.Justs = nil
	if findings := facts.Just(); findings != nil {
		t.Errorf("win-just = %+v, want no line: doctor's line about just says that it is missing", findings)
	}
}

func TestAProfileMayHaveMoreThanOneProblem(t *testing.T) {
	t.Parallel()
	script := said("profile=p\r\nlegacy=l\r\nblock-init=yes\r\nblock-activate=yes\r\nblock-corepack=yes\r\n" +
		"starship-before-mise=no\r\nmise-block=unclosed\r\njev-block=unclosed\r\nlegacy-blocks=yes\r\n")
	want := []string{"win-deploy OK", "win-profile-mise-unclosed WARN", "win-profile-jev-unclosed WARN", "win-profile-legacy WARN"}
	if got := levels(winhost.Profile(script)); !slices.Equal(got, want) {
		t.Errorf("profile = %q, want %q", got, want)
	}
}

func TestAGitBehindAShimIsFoundByWhatItSaysItself(t *testing.T) {
	t.Parallel()
	const shim, install = `C:\Users\x\scoop\shims\git.exe`, `C:\Program Files\Git`
	execPath := said("C:/Program Files/Git/mingw64/libexec/git-core\n")
	if got := winhost.GitRoot(shim, execPath); got != install {
		t.Errorf("GitRoot() = %q, want the install behind the shim", got)
	}
	if got := winhost.GitRoot(install+`\cmd\git.exe`, machine.Answer{}); got != install {
		t.Errorf("GitRoot() = %q, want the install that has the git", got)
	}
	if got := winhost.GitRoot(shim, machine.Answer{Found: true, ExitCode: 1}); got != "" {
		t.Errorf("GitRoot() = %q, want none when git does not say", got)
	}
	facts := deployed()
	facts.Git, facts.GitRoot = shim, ""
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
