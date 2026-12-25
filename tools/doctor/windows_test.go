package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

// winGetHome builds a doctor whose only files are the WinGet shims given.
func winGetHome(t *testing.T, names ...string) *doctor {
	t.Helper()
	contents := map[string]string{}
	for _, name := range names {
		contents[filepath.Join(`C:\Users\x`, "AppData", "Local", "Microsoft", "WinGet", "Links", name)] = ""
	}
	return &doctor{
		commands: fake.NewCommands(),
		files:    fake.NewFiles(contents),
		root:     `C:\checkout`,
		home:     `C:\Users\x`,
		host:     machine.Host{OS: machine.Windows},
		env:      func(string) string { return "" },
	}
}

func TestAWinGetShimIsFoundByItsWindowsName(t *testing.T) {
	// Windows runs claude.exe; the shim never carries the bare name. The
	// shell version asked `[ -e "$links/claude" ]`, which Git Bash answers
	// for claude.exe too.
	links := winGetHome(t, "claude.exe", "ffmpeg.exe").winGetLinks()
	if len(links) != 1 || links[0] != "claude" {
		t.Fatalf("want the claude shim, got %v", links)
	}
}

func TestAWinGetShimWithoutAnExtensionStillCounts(t *testing.T) {
	links := winGetHome(t, "codex").winGetLinks()
	if len(links) != 1 || links[0] != "codex" {
		t.Fatalf("want the codex shim, got %v", links)
	}
}

func TestANameThatIsNotManagedByMiseIsNotAShim(t *testing.T) {
	if links := winGetHome(t, "ffmpeg.exe").winGetLinks(); len(links) != 0 {
		t.Fatalf("want no shim, got %v", links)
	}
}

// profileHost builds a doctor whose ps_profile_facts.sh answers as told.
func profileHost(t *testing.T, stdout string, exitCode int) *doctor {
	t.Helper()
	commands := fake.NewCommands()
	commands.Install("bash", fake.Reply{Stdout: stdout, ExitCode: exitCode})
	return &doctor{
		commands: commands,
		files:    fake.NewFiles(map[string]string{}),
		root:     `C:\checkout`,
		home:     `C:\Users\x`,
		host:     machine.Host{OS: machine.Windows},
		env:      func(string) string { return "" },
	}
}

const profileAnswer = `profile=C:\Users\x\profile.ps1
legacy=C:\Users\x\Documents\profile.ps1
block-init=yes
block-activate=yes
block-corepack=yes
starship-before-mise=no
mise-block=current
jev-block=current
legacy-blocks=no
`

func TestAProfileThatCouldNotBeReadIsNotReportedAsMissingBlocks(t *testing.T) {
	findings := profileHost(t, "", 127).profileLines()
	if len(findings) != 1 {
		t.Fatalf("want one line about the unreadable profile, got %v", lineTexts(findings))
	}
	line := findings[0].Line.String()
	if !strings.HasPrefix(line, "WARN win-profile-facts") {
		t.Fatalf("want a WARN about the facts, got %q", line)
	}
	for _, claim := range []string{"profile:init", "profile:activate", "profile:corepack"} {
		if strings.Contains(line, claim) {
			t.Fatalf("the line claims %q about blocks it never read: %q", claim, line)
		}
	}
}

func TestAnAnswerMissingAKeyIsTreatedAsUnreadable(t *testing.T) {
	findings := profileHost(t, "profile=C:\\Users\\x\\profile.ps1\n", 0).profileLines()
	if len(findings) != 1 || !strings.HasPrefix(findings[0].Line.String(), "WARN win-profile-facts") {
		t.Fatalf("want one WARN about the facts, got %v", lineTexts(findings))
	}
}

func TestACompleteAnswerIsJudgedAsBefore(t *testing.T) {
	findings := profileHost(t, profileAnswer, 0).profileLines()
	if len(findings) == 0 {
		t.Fatal("want the profile lines")
	}
	for _, finding := range findings {
		if strings.Contains(finding.Line.String(), "win-profile-facts") {
			t.Fatalf("a complete answer must not warn about the facts: %v", lineTexts(findings))
		}
	}
}

func lineTexts(findings []machine.Finding) []string {
	texts := make([]string, 0, len(findings))
	for _, finding := range findings {
		texts = append(texts, finding.Line.String())
	}
	return texts
}

// wide writes text the way wsl.exe does: UTF-16LE.
func wide(text string) string {
	var out strings.Builder
	for _, b := range []byte(text) {
		out.WriteByte(b)
		out.WriteByte(0)
	}
	return out.String()
}

func TestOnlyDistrosThatAlreadyRunAreAskedAboutTheirRoot(t *testing.T) {
	t.Parallel()
	commands := fake.NewCommands()
	commands.Install("wsl.exe", fake.Reply{Stdout: wide("Ubuntu-26.04\r\nMy Distro\r\n")})
	d := &doctor{commands: commands, host: machine.Host{OS: machine.Windows}}

	probe := d.wslProbe()
	if !probe.Listed || len(probe.Roots) != 2 {
		t.Fatalf("probe = %+v, want both running distros", probe)
	}
	calls := commands.Calls()
	// `-d` boots a stopped distro, so the list must be of running ones only
	// and must come first.
	if want := []string{"-l", "--running", "-q"}; !slices.Equal(calls[0].Args, want) {
		t.Fatalf("first call = %q, want %q", calls[0].Args, want)
	}
	for i, distro := range []string{"Ubuntu-26.04", "My Distro"} {
		if args := calls[i+1].Args; len(args) < 2 || args[0] != "-d" || args[1] != distro {
			t.Errorf("call %d = %q, want it to ask %q", i+1, args, distro)
		}
	}
	if len(calls) != 3 {
		t.Errorf("calls = %v, want one for the list and one per running distro", calls)
	}
}

func TestNoDistroIsAskedWhenNoneRunsOrTheListFails(t *testing.T) {
	t.Parallel()
	for name, reply := range map[string]fake.Reply{
		"none runs":      {},
		"the list fails": {Stdout: wide("Ubuntu-26.04\r\n"), ExitCode: 127},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			commands := fake.NewCommands()
			commands.Install("wsl.exe", reply)
			d := &doctor{commands: commands, host: machine.Host{OS: machine.Windows}}
			d.wslProbe()
			if calls := commands.Calls(); len(calls) != 1 {
				t.Errorf("calls = %v, want the list and nothing else", calls)
			}
		})
	}
}

func TestAGitBehindAShimIsFoundByAskingIt(t *testing.T) {
	t.Parallel()
	// The fake finds git at a path that says nothing about an install, as a
	// scoop shim does.
	commands := fake.NewCommands()
	commands.Install("git", fake.Reply{Stdout: "C:/Users/x/scoop/apps/git/current/mingw64/libexec/git-core\n"})
	d := &doctor{commands: commands, host: machine.Host{OS: machine.Windows}}
	if _, root := d.gitInstall(); root != `C:\Users\x\scoop\apps\git\current` {
		t.Errorf("root = %q, want the install behind the shim", root)
	}
	none := &doctor{commands: fake.NewCommands(), host: machine.Host{OS: machine.Windows}}
	if exe, root := none.gitInstall(); exe != "" || root != "" {
		t.Errorf("without git = %q, %q; want neither", exe, root)
	}
}
