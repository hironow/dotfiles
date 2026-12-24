package main

import (
	"path/filepath"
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
