package machine_test

import (
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

var (
	linux   = machine.Host{OS: machine.Linux}
	wsl     = machine.Host{OS: machine.Linux, WSL: true}
	mac     = machine.Host{OS: machine.Darwin}
	windows = machine.Host{OS: machine.Windows}
)

func only(t *testing.T, findings []machine.Finding) report.Line {
	t.Helper()
	if len(findings) != 1 {
		t.Fatalf("got %d findings, want exactly 1: %+v", len(findings), findings)
	}
	return findings[0].Line
}

func names(findings []machine.Finding) []string {
	out := make([]string, 0, len(findings))
	for _, f := range findings {
		out = append(out, f.Line.Name)
	}
	return out
}

func TestAToolThisRepoCannotWorkWithoutIsAnError(t *testing.T) {
	t.Parallel()
	present := only(t, machine.Required("git", machine.Tool{Found: true, Version: "git version 2.56.0"}))
	if present.Level != report.OK || present.Detail != "git version 2.56.0" {
		t.Errorf("a present tool = %+v, want OK with its version", present)
	}
	missing := only(t, machine.Required("git", machine.Tool{}))
	if missing.Level != report.Err {
		t.Errorf("a missing required tool = %+v, want ERR", missing)
	}
}

func TestAToolTheWorkCanGoOnWithoutIsOnlyAWarning(t *testing.T) {
	t.Parallel()
	missing := only(t, machine.Optional("rustc", machine.Tool{}))
	if missing.Level != report.Warn {
		t.Errorf("a missing optional tool = %+v, want WARN", missing)
	}
}

func TestAToolThatDoesNotWorkIsReportedLikeAMissingOne(t *testing.T) {
	t.Parallel()
	broken := machine.Tool{Found: true, Failure: "exit 72: it requires Xcode"}
	for name, c := range map[string]struct {
		findings []machine.Finding
		want     report.Level
	}{
		"required":        {machine.Required("git", broken), report.Err},
		"optional":        {machine.Optional("just", broken), report.Warn},
		"brew on a Mac":   {machine.Brew(mac, broken), report.Warn},
		"brew on Linux":   {machine.Brew(linux, broken), report.Warn},
		"gcloud":          {machine.Gcloud(linux, broken, ""), report.Warn},
		"gcloud in a WSL": {machine.Gcloud(wsl, broken, "/mnt/c/gcloud.cmd"), report.Warn},
		"pnpm":            {machine.Pnpm(linux, broken), report.Warn},
	} {
		if got := only(t, c.findings); got.Level != c.want || got.Detail != "does not work: exit 72: it requires Xcode" {
			t.Errorf("%s = %+v, want %s with what it said", name, got, c.want)
		}
	}
}

func TestPodmanIsJudgedByBothItsVersions(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		host  machine.Host
		facts machine.PodmanFacts
		want  report.Level
		says  string
	}{
		{
			name:  "a reachable engine",
			host:  linux,
			facts: machine.PodmanFacts{Installed: true, CLIVersion: "podman version 5.7.1", EngineVersion: "5.7.1"},
			want:  report.OK,
		},
		{
			name:  "no podman at all",
			host:  linux,
			facts: machine.PodmanFacts{},
			want:  report.Err,
			says:  "podman-install",
		},
		{
			name:  "a CLI version that cannot be read",
			host:  linux,
			facts: machine.PodmanFacts{Installed: true},
			want:  report.Err,
		},
		{
			name:  "a CLI older than 5",
			host:  linux,
			facts: machine.PodmanFacts{Installed: true, CLIVersion: "podman version 4.9.4"},
			want:  report.Err,
			says:  "5+",
		},
		{
			name:  "a CLI version in an unknown shape",
			host:  linux,
			facts: machine.PodmanFacts{Installed: true, CLIVersion: "podman, release candidate"},
			want:  report.Err,
		},
		{
			name:  "the Windows CLI, named podman.exe",
			host:  windows,
			facts: machine.PodmanFacts{Installed: true, CLIVersion: "podman.exe version 5.7.1", EngineVersion: "5.7.1"},
			want:  report.OK,
		},
		{
			name:  "an engine older than 5",
			host:  linux,
			facts: machine.PodmanFacts{Installed: true, CLIVersion: "podman version 5.7.1", EngineVersion: "4.9.4"},
			want:  report.Err,
		},
		{
			name:  "an engine version in an unknown shape",
			host:  linux,
			facts: machine.PodmanFacts{Installed: true, CLIVersion: "podman version 5.7.1", EngineVersion: "unreadable"},
			want:  report.Err,
		},
		{
			name:  "no engine on Linux",
			host:  linux,
			facts: machine.PodmanFacts{Installed: true, CLIVersion: "podman version 5.7.1"},
			want:  report.Warn,
		},
		{
			name: "no engine and no machine on native Windows",
			host: windows,
			facts: machine.PodmanFacts{
				Installed: true, CLIVersion: "podman version 5.7.1",
				MachinesListed: true,
			},
			want: report.Info,
			says: "machine",
		},
		{
			name: "no engine but a machine on native Windows",
			host: windows,
			facts: machine.PodmanFacts{
				Installed: true, CLIVersion: "podman version 5.7.1",
				MachinesListed: true, Machines: []string{"podman-machine-default"},
			},
			want: report.Warn,
		},
		{
			name: "no engine and an unreadable machine list on native Windows",
			host: windows,
			facts: machine.PodmanFacts{
				Installed: true, CLIVersion: "podman version 5.7.1",
			},
			want: report.Warn,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			line := only(t, machine.Podman(c.host, c.facts))
			if line.Level != c.want {
				t.Fatalf("podman = %+v, want %s", line, c.want)
			}
			if c.says != "" && !strings.Contains(line.Detail, c.says) {
				t.Errorf("detail = %q, want it to mention %q", line.Detail, c.says)
			}
		})
	}
}

func TestBrewIsRequiredOnlyWhereItIsUsed(t *testing.T) {
	t.Parallel()
	cases := []struct {
		host  machine.Host
		found bool
		want  []report.Level // empty means: no line at all
	}{
		{mac, false, []report.Level{report.Warn}},
		{mac, true, []report.Level{report.OK}},
		{linux, false, []report.Level{report.Info}},
		{linux, true, []report.Level{report.OK}},
		{windows, false, nil},
		{windows, true, nil},
	}
	for _, c := range cases {
		findings := machine.Brew(c.host, machine.Tool{Found: c.found, Version: "Homebrew 5.0.0"})
		if len(findings) != len(c.want) {
			t.Fatalf("brew on %v (found=%v) = %+v, want %d line(s)", c.host.OS, c.found, findings, len(c.want))
		}
		if len(c.want) == 1 && findings[0].Line.Level != c.want[0] {
			t.Errorf("brew on %v (found=%v) = %+v, want %s", c.host.OS, c.found, findings[0].Line, c.want[0])
		}
	}
}

func TestHomebrewDockerPackagesAreNamedWithTheirUninstallCommand(t *testing.T) {
	t.Parallel()
	brew := machine.Tool{Found: true, Version: "Homebrew 5.0.0"}
	if findings := machine.BrewDocker(linux, brew, machine.BrewPackages{Readable: true}); len(findings) != 0 {
		t.Errorf("brew-docker off macOS = %+v, want no line", findings)
	}
	clean := only(t, machine.BrewDocker(mac, brew, machine.BrewPackages{
		Readable: true,
		Formulae: []string{"docker", "git", "podman"},
		Casks:    []string{"firefox"},
	}))
	if clean.Level != report.OK {
		t.Errorf("a machine with only the docker client formula = %+v, want OK", clean)
	}
	dirty := only(t, machine.BrewDocker(mac, brew, machine.BrewPackages{
		Readable: true,
		Formulae: []string{"docker-compose"},
		Casks:    []string{"docker", "orbstack"},
	}))
	if dirty.Level != report.Warn {
		t.Fatalf("a machine with Docker packages = %+v, want WARN", dirty)
	}
	for _, want := range []string{"docker-compose", "orbstack", "brew uninstall --formula", "brew uninstall --cask"} {
		if !strings.Contains(dirty.Detail, want) {
			t.Errorf("detail = %q, want it to mention %q", dirty.Detail, want)
		}
	}
	onlyCasks := only(t, machine.BrewDocker(mac, brew, machine.BrewPackages{
		Readable: true,
		Formulae: []string{"git"},
		Casks:    []string{"orbstack"},
	}))
	if strings.Contains(onlyCasks.Detail, "--formula") {
		t.Errorf("detail = %q, want no command for formulae when none is disallowed", onlyCasks.Detail)
	}
	unreadable := only(t, machine.BrewDocker(mac, brew, machine.BrewPackages{}))
	if unreadable.Level != report.Warn || !strings.Contains(unreadable.Detail, "unchecked") {
		t.Errorf("an unreadable package list = %+v, want a WARN that says it is unchecked", unreadable)
	}
	// Without Homebrew there is no list to read, and Brew has already said so.
	if findings := machine.BrewDocker(mac, machine.Tool{}, machine.BrewPackages{}); len(findings) != 0 {
		t.Errorf("a Mac without Homebrew = %+v, want no line", findings)
	}
}

func TestOnlyWslLooksForAGcloudOnTheWindowsSide(t *testing.T) {
	t.Parallel()
	onPath := only(t, machine.Gcloud(wsl, machine.Tool{Found: true, Version: "Google Cloud SDK 500.0.0"}, ""))
	if onPath.Level != report.OK {
		t.Errorf("gcloud on PATH = %+v, want OK", onPath)
	}
	fact := only(t, machine.Gcloud(wsl, machine.Tool{}, "/mnt/c/Users/x/AppData/Local/Google/Cloud SDK/google-cloud-sdk/bin/gcloud.cmd"))
	if fact.Level != report.Info || !strings.Contains(fact.Detail, "/mnt/c/") {
		t.Errorf("the Windows SDK seen from WSL = %+v, want an INFO naming it", fact)
	}
	missing := only(t, machine.Gcloud(wsl, machine.Tool{}, ""))
	if missing.Level != report.Warn {
		t.Errorf("no gcloud anywhere = %+v, want WARN", missing)
	}
	elsewhere := only(t, machine.Gcloud(linux, machine.Tool{}, "/mnt/c/whatever"))
	if elsewhere.Level != report.Warn {
		t.Errorf("a Windows path off WSL = %+v, want WARN: no /mnt is looked at there", elsewhere)
	}
}

func TestPnpmIsCheckedEverywhereButNativeWindows(t *testing.T) {
	t.Parallel()
	if findings := machine.Pnpm(windows, machine.Tool{}); len(findings) != 0 {
		t.Errorf("pnpm on native Windows = %+v, want no line", findings)
	}
	missing := only(t, machine.Pnpm(linux, machine.Tool{}))
	if missing.Level != report.Warn {
		t.Errorf("pnpm missing on Linux = %+v, want WARN", missing)
	}
}

func TestThePathValidatorsSpeakForThemselves(t *testing.T) {
	t.Parallel()
	cases := []struct {
		exit int
		want report.Level
	}{{0, report.OK}, {2, report.Warn}, {1, report.Warn}, {127, report.Warn}}
	for _, c := range cases {
		line := only(t, machine.PathDuplicates(machine.Validation{ExitCode: c.exit}))
		if line.Level != c.want {
			t.Errorf("PATH with exit %d = %+v, want %s", c.exit, line, c.want)
		}
	}
	if findings := machine.PathWindows(linux, machine.Validation{}); len(findings) != 0 {
		t.Error("the Windows PATH leak check printed a line outside WSL")
	}
	if findings := machine.PathWindows(windows, machine.Validation{}); len(findings) != 0 {
		t.Error("the Windows PATH leak check printed a line on native Windows, where no /mnt exists")
	}
	inWsl := only(t, machine.PathWindows(wsl, machine.Validation{ExitCode: 2, Output: "3: /mnt/c/Windows"}))
	if inWsl.Level != report.Warn {
		t.Errorf("a leaking PATH in WSL = %+v, want WARN", inWsl)
	}
	if notes := machine.PathWindows(wsl, machine.Validation{ExitCode: 2, Output: "3: /mnt/c/Windows"})[0].Notes; len(notes) != 1 {
		t.Errorf("notes = %v, want the validator's own output kept under the line", notes)
	}
}

func TestZshIsTheSupportedShellOnLinuxOnly(t *testing.T) {
	t.Parallel()
	for _, host := range []machine.Host{mac, windows} {
		if findings := machine.Zsh(host, false, "/bin/bash"); len(findings) != 0 {
			t.Errorf("zsh on %v = %+v, want no line", host.OS, findings)
		}
	}
	missing := only(t, machine.Zsh(linux, false, "/bin/bash"))
	if missing.Level != report.Warn || !strings.Contains(missing.Detail, "apt-get") {
		t.Errorf("no zsh = %+v, want a WARN that says how to install it", missing)
	}
	wrongShell := only(t, machine.Zsh(linux, true, "/bin/bash"))
	if wrongShell.Level != report.Warn || !strings.Contains(wrongShell.Detail, "chsh") {
		t.Errorf("zsh installed but not the login shell = %+v, want a WARN that says how to switch", wrongShell)
	}
	if !strings.Contains(wrongShell.Detail, "/bin/bash") {
		t.Errorf("detail = %q, want the login shell named", wrongShell.Detail)
	}
	noShell := only(t, machine.Zsh(linux, true, ""))
	if noShell.Level != report.Warn || !strings.Contains(noShell.Detail, "unknown") {
		t.Errorf("no login shell read = %+v, want a WARN that calls it unknown", noShell)
	}
	for _, shell := range []string{"/usr/bin/zsh", "/zsh", "zsh"} {
		ok := only(t, machine.Zsh(linux, true, shell))
		if ok.Level != report.OK {
			t.Errorf("login shell %q = %+v, want OK", shell, ok)
		}
	}
}

func TestTheClipboardCheckBelongsToWslAndNeverCopiesAnything(t *testing.T) {
	t.Parallel()
	for _, host := range []machine.Host{linux, mac, windows} {
		if findings := machine.WslClipboard(host, machine.Clipboard{}); len(findings) != 0 {
			t.Errorf("wsl-clipboard on %v = %+v, want no line", host.OS, findings)
		}
	}
	cases := []struct {
		name string
		c    machine.Clipboard
		want report.Level
	}{
		{"no tools", machine.Clipboard{}, report.Warn},
		{"tools but no session", machine.Clipboard{Installed: true}, report.Warn},
		{"a session without its socket", machine.Clipboard{
			Installed: true, WaylandDisplay: "wayland-0", RuntimeDir: "/run/user/1000",
		}, report.Warn},
		{"a session with its socket", machine.Clipboard{
			Installed: true, WaylandDisplay: "wayland-0", RuntimeDir: "/run/user/1000",
			SocketPresent: true,
		}, report.OK},
		{"an absolute display with its socket", machine.Clipboard{
			Installed: true, WaylandDisplay: "/run/user/1000/wayland-0", RuntimeDir: "/run/user/1000",
			SocketPresent: true,
		}, report.OK},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			line := only(t, machine.WslClipboard(wsl, c.c))
			if line.Level != c.want {
				t.Errorf("wsl-clipboard = %+v, want %s", line, c.want)
			}
		})
	}
}

func TestAWslUserWithoutARuntimeDirectoryIsToldWhyAndWhatToDo(t *testing.T) {
	t.Parallel()
	for _, host := range []machine.Host{linux, mac, windows} {
		if findings := machine.WslRuntimeDir(host, machine.RuntimeDir{UID: 1000}); len(findings) != 0 {
			t.Errorf("wsl-runtime-dir on %v = %+v, want no line", host.OS, findings)
		}
	}
	// Root's Podman does not use /run/user.
	if findings := machine.WslRuntimeDir(wsl, machine.RuntimeDir{}); len(findings) != 0 {
		t.Errorf("wsl-runtime-dir of root = %+v, want no line", findings)
	}
	line := only(t, machine.WslRuntimeDir(wsl, machine.RuntimeDir{UID: 1000, Present: true}))
	if line.Level != report.OK || !strings.Contains(line.Detail, "/run/user/1000") {
		t.Errorf("wsl-runtime-dir that is there = %+v, want OK", line)
	}
	line = only(t, machine.WslRuntimeDir(wsl, machine.RuntimeDir{UID: 1}))
	if line.Level != report.Warn {
		t.Errorf("wsl-runtime-dir that is missing = %+v, want WARN", line)
	}
	for _, want := range []string{"/run/user/1 is missing", "no login session", "loginctl enable-linger"} {
		if !strings.Contains(line.Detail, want) {
			t.Errorf("wsl-runtime-dir = %q, want %q in it", line.Detail, want)
		}
	}
}

func TestAHalfSetWslgSessionIsAMissingSessionNotAMissingSocket(t *testing.T) {
	t.Parallel()
	for _, half := range []machine.Clipboard{
		{Installed: true, WaylandDisplay: "wayland-0"},
		{Installed: true, RuntimeDir: "/run/user/1000"},
	} {
		line := only(t, machine.WslClipboard(wsl, half))
		if line.Level != report.Warn || !strings.Contains(line.Detail, "WAYLAND_DISPLAY/XDG_RUNTIME_DIR") {
			t.Errorf("wsl-clipboard with %+v = %+v, want a WARN about the session", half, line)
		}
	}
}

func TestAnAbsoluteWaylandDisplayNamesTheSocketItself(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"wayland-0":               "/run/user/1000/wayland-0",
		"/mnt/wslg/run/wayland-0": "/mnt/wslg/run/wayland-0",
	}
	for display, want := range cases {
		c := machine.Clipboard{WaylandDisplay: display, RuntimeDir: "/run/user/1000"}
		if got := c.SocketPath(); got != want {
			t.Errorf("SocketPath() with display %q = %q, want %q", display, got, want)
		}
	}
}

func TestASweepThatCouldNotRunNeverReportsACleanMachine(t *testing.T) {
	t.Parallel()
	for _, sweep := range []func(machine.Sweep) []machine.Finding{machine.NpmRogue, machine.PythonRetired} {
		unran := only(t, sweep(machine.Sweep{Unanswered: []string{"mise: exit 1", "brew: exit 2"}}))
		if unran.Level != report.Warn || !strings.Contains(unran.Detail, "could not") ||
			!strings.HasSuffix(unran.Detail, ": mise: exit 1; brew: exit 2") {
			t.Errorf("a sweep that did not run = %+v, want a WARN that says so", unran)
		}
		clean := only(t, sweep(machine.Sweep{}))
		if clean.Level != report.OK {
			t.Errorf("a sweep that found nothing = %+v, want OK", clean)
		}
		found := sweep(machine.Sweep{Findings: []string{"a", "b"}})
		line := only(t, found)
		if line.Level != report.Warn || !strings.Contains(line.Detail, "2") {
			t.Errorf("a sweep with findings = %+v, want a WARN that counts them", line)
		}
		if notes := found[0].Notes; len(notes) != 2 || notes[0] != "    a" || notes[1] != "    b" {
			t.Errorf("notes = %q, want each finding indented under the line", notes)
		}
		if both := sweep(machine.Sweep{Findings: []string{"a"}, Unanswered: []string{"b"}}); len(both) != 2 {
			t.Errorf("findings = %+v, want what was found and what was not looked at", both)
		}
	}
}

func TestTheDumpHostAliasIsNamedOrItsAbsenceExplained(t *testing.T) {
	t.Parallel()
	resolved := only(t, machine.DumpHost("h-nn"))
	if resolved.Level != report.OK || !strings.Contains(resolved.Detail, "h-nn") {
		t.Errorf("a resolved alias = %+v, want OK naming it", resolved)
	}
	unresolved := only(t, machine.DumpHost(""))
	if unresolved.Level != report.Warn || !strings.Contains(unresolved.Detail, "just set-host") {
		t.Errorf("no alias = %+v, want a WARN with the fix", unresolved)
	}
}

func TestARunningDistroRootIsJudgedAndNeverGuessed(t *testing.T) {
	t.Parallel()
	if findings := machine.WslRoots(linux, machine.WslProbe{Listed: true}); len(findings) != 0 {
		t.Error("the WSL root check ran outside native Windows")
	}
	if findings := machine.WslRoots(windows, machine.WslProbe{Listed: true}); len(findings) != 0 {
		t.Error("a machine with no running distro got a line")
	}
	unlisted := only(t, machine.WslRoots(windows, machine.WslProbe{}))
	if unlisted.Level != report.Info || unlisted.Name != "wsl-ext4" {
		t.Errorf("an unreadable distro list = %+v, want one INFO wsl-ext4 line", unlisted)
	}

	cases := []struct {
		root string
		want report.Level
		says string
	}{
		{"ext4 rw,relatime,errors=remount-ro", report.OK, "ext4"},
		{"ext4 ro,relatime", report.Warn, "read-only"},
		{"overlay rw,relatime", report.Warn, "read-only"},
		{"tmpfs rw,nosuid", report.Warn, "read-only"},
		// doctor.sh prints nothing at all for an answer it did not expect.
		{"btrfs rw,relatime", report.Info, "btrfs rw,relatime"},
		{"btrfs ro,relatime", report.Info, "btrfs ro,relatime"},
		{"ext4 relatime", report.Info, "ext4 relatime"},
		{"ext4", report.Info, "does not judge"},
		{"", report.Info, "no answer"},
	}
	for _, c := range cases {
		t.Run(c.root, func(t *testing.T) {
			t.Parallel()
			findings := machine.WslRoots(windows, machine.WslProbe{
				Listed: true,
				Roots:  []machine.DistroRoot{{Distro: "Ubuntu", Mount: c.root}},
			})
			line := only(t, findings)
			if line.Name != "wsl-ext4-Ubuntu" {
				t.Fatalf("name = %q, want the distro in it", line.Name)
			}
			if line.Level != c.want || !strings.Contains(line.Detail, c.says) {
				t.Errorf("root %q = %+v, want %s mentioning %q", c.root, line, c.want, c.says)
			}
		})
	}
}

func TestTheDockerDesktopDistrosAreNotThisRepositorysBusiness(t *testing.T) {
	t.Parallel()
	findings := machine.WslRoots(windows, machine.WslProbe{
		Listed: true,
		Roots: []machine.DistroRoot{
			{Distro: "docker-desktop", Mount: "overlay rw"},
			{Distro: "Ubuntu", Mount: "ext4 rw"},
		},
	})
	if got := names(findings); len(got) != 1 || got[0] != "wsl-ext4-Ubuntu" {
		t.Errorf("names = %v, want only the distro this repository manages", got)
	}
}

func TestPodmanComposeMustActuallyRun(t *testing.T) {
	t.Parallel()
	ok := only(t, machine.PodmanCompose(true, true, "podman-compose version 1.5.0"))
	if ok.Level != report.OK {
		t.Errorf("a provider that answers = %+v, want OK", ok)
	}
	// podman-compose names podman's version first, then its own.
	both := only(t, machine.PodmanCompose(true, true, "podman version 6.1.4\r\npodman-compose version 1.6.0\r\n\r\n"))
	if want := "podman version 6.1.4; podman-compose version 1.6.0"; both.Detail != want {
		t.Errorf("detail = %q, want both versions on one line: %q", both.Detail, want)
	}
	cannotRun := only(t, machine.PodmanCompose(true, false, ""))
	if cannotRun.Level != report.Err || !strings.Contains(cannotRun.Detail, "mise") {
		t.Errorf("a provider that cannot run = %+v, want an ERR about its environment", cannotRun)
	}
	missing := only(t, machine.PodmanCompose(false, false, ""))
	if missing.Level != report.Err {
		t.Errorf("no provider at all = %+v, want ERR", missing)
	}
}
