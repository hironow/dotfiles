package main

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

const (
	// Windows takes both slashes, and only these work in a test on Linux too.
	windowsHome = "C:/Users/x"
	gitCurrent  = `C:\Users\x\scoop\apps\git\current`
	gitVersion  = `C:\Users\x\scoop\apps\git\2.56.1`
	// registry is what PowerShell prints for the Machine PATH.
	registry = "[Environment]::GetEnvironmentVariable('Path','Machine')"
)

// windowsRig is a native Windows host with the files given.
func windowsRig(contents map[string]string) *rig {
	r := newRig(contents)
	r.host.OS = machine.Windows
	r.home, r.root = windowsHome, "C:/checkout"
	r.environ = []string{"APPDATA=" + windowsHome + "/AppData/Roaming", `SYSTEMROOT=D:\Windows`}
	return r
}

func TestAWindowsHostThatIsDeployedHasNothingToWarnAbout(t *testing.T) {
	t.Parallel()
	r := windowsRig(map[string]string{
		windowsHome + "/AppData/Roaming/uv/uv.toml": "",
		windowsHome + "/.config/mise/config.toml":   "[tools]",
		"C:/checkout/config/mise/config.toml":       "[tools]",
		// Another program's shim shadows nothing.
		windowsHome + "/AppData/Local/Microsoft/WinGet/Links/ffmpeg.exe": "",
	})
	// The PATH names the junction of scoop, and git the versioned folder.
	r.files.Link(gitCurrent, gitVersion)
	path := gitCurrent + `\bin;C:\Windows\System32;` + gitCurrent + `\usr\bin;` + gitCurrent + `\cmd`
	r.commands.Install("powershell.exe", fake.Reply{Stdout: path + "\r\n"})
	// The fake finds git at a path that says nothing about an install, as a
	// scoop shim does.
	r.commands.Install("git", fake.Reply{Stdout: "C:/Users/x/scoop/apps/git/2.56.1/mingw64/libexec/git-core\n"})
	r.commands.Install("bash", fake.Reply{Stdout: profileAnswer})
	for _, name := range []string{"jq", "shellcheck", "mise"} {
		r.commands.Install(name, fake.Reply{})
	}
	byName := linesOf(r.doctor)
	for name, text := range map[string]string{
		"win-machine-path": "System32",
		"win-cygpath":      gitVersion + `\usr\bin`,
		"win-git-cmd":      gitVersion + `\cmd`,
		"win-bash-shadow":  `before System32`,
		"win-deploy":       "in sync",
		"win-uv-hardening": "quarantine active",
		"win-clis":         "present",
		"winget-shadow":    "no WinGet copies",
	} {
		wants(t, byName, name, report.OK, text)
	}
	if lines := byName["win-git-install"]; lines != nil {
		t.Errorf("win-git-install = %v, want no line for an install that was found", lines)
	}
}

func TestAGitThatNamesItsLinkIsTheOneOnThePath(t *testing.T) {
	t.Parallel()
	r := windowsRig(nil)
	r.files.Link(gitCurrent, gitVersion)
	r.commands.Install("powershell.exe", fake.Reply{Stdout: gitCurrent + `\usr\bin;` + gitVersion + `\cmd` + "\r\n"})
	r.commands.Install("git", fake.Reply{Stdout: "C:/Users/x/scoop/apps/git/current/mingw64/libexec/git-core\n"})
	byName := linesOf(r.doctor)
	wants(t, byName, "win-cygpath", report.OK, `\usr\bin`)
	wants(t, byName, "win-git-cmd", report.OK, `\cmd`)
}

func TestAWinGetCopyOfAManagedCliIsNamed(t *testing.T) {
	t.Parallel()
	for _, shim := range []string{"claude.exe", "claude"} {
		r := windowsRig(map[string]string{windowsHome + "/AppData/Local/Microsoft/WinGet/Links/" + shim: ""})
		r.commands.Install("mise", fake.Reply{Stdout: "/x"})
		wants(t, linesOf(r.doctor), "winget-shadow", report.Warn, "on PATH: claude --")
	}
}

func TestAJustThatOnlyAnotherShellFindsFirstIsAskedToo(t *testing.T) {
	t.Parallel()
	place := func(folder string) string { return filepath.FromSlash("/" + folder + "/just.exe") }
	r := windowsRig(map[string]string{
		"C:/checkout/justfile": "set minimum-version := \"1.59.0\"\n", "/mise/just.exe": "", "/scoop/shims/just.exe": "",
	})
	r.environ = append(r.environ, "PATH="+strings.Join([]string{"/mise", "/empty", "/scoop/shims"}, string(filepath.ListSeparator)))
	r.commands.Install(place("mise"), fake.Reply{Stdout: "just 1.59.0\n"})
	r.commands.Install(place("scoop/shims"), fake.Reply{Stdout: "just 1.58.0\n"})
	wants(t, linesOf(r.doctor), "win-just", report.Warn, place("scoop/shims")+" (1.58.0)")

	r.commands.Install(place("scoop/shims"), fake.Reply{Stdout: "just 1.59.0\n"})
	wants(t, linesOf(r.doctor), "win-just", report.OK, "1.59.0")
}

func TestPowerShellIsFoundWhereWindowsKeepsItWhenPathLostIt(t *testing.T) {
	t.Parallel()
	r := windowsRig(nil)
	r.commands.Install(`D:\Windows\System32\WindowsPowerShell\v1.0\powershell.exe`, fake.Reply{Stdout: `C:\Windows\System32`})
	wants(t, linesOf(r.doctor), "win-machine-path", report.OK, "System32")
	if args := r.commands.Calls()[0].Args; !strings.HasSuffix(args[len(args)-1], registry) {
		t.Errorf("PowerShell was asked %q, want the PATH of the registry", args)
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
