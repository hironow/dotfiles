package diagnosis

import (
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/aitools"
	"github.com/hironow/dotfiles/tools/doctor/internal/guards"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/npmrogue"
	"github.com/hironow/dotfiles/tools/doctor/internal/pythonretired"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

func said(text string) machine.Answer { return machine.Answer{Found: true, Stdout: text} }

// names are those of the lines, in their order.
func names(findings []machine.Finding) []string {
	var out []string
	for _, finding := range findings {
		out = append(out, finding.Line.Name)
	}
	return out
}

func TestTheLinesOfAMachineComeInOneOrder(t *testing.T) {
	t.Parallel()
	tools := []string{"bash", "git", "podman", "podman-compose", "just", "uv", "mise", "brew"}
	cases := map[machine.Host][]string{
		{OS: machine.Linux}: slices.Concat(tools,
			[]string{"gcloud", "pnpm", "npm", "rustc", "PATH", "zsh", "npm-rogue", "python-retired", "dump-host"}),
		{OS: machine.Linux, WSL: true}: slices.Concat(tools,
			[]string{"gcloud", "pnpm", "npm", "rustc", "PATH", "PATH-windows", "zsh", "wsl-runtime-dir", "wsl-clipboard", "npm-rogue", "python-retired", "dump-host"}),
		{OS: machine.Darwin}: slices.Concat(tools,
			[]string{"brew-docker", "gcloud", "pnpm", "npm", "rustc", "PATH", "npm-rogue", "python-retired", "dump-host"}),
		{OS: machine.Windows}: slices.Concat(tools[:7],
			[]string{
				"gcloud", "npm", "rustc", "PATH", "npm-rogue", "python-retired", "dump-host",
				"win-machine-path", "win-git-install", "wsl-ext4", "win-profile-facts", "win-uv-hardening", "win-clis", "winget-shadow",
			}),
	}
	versions := map[string]machine.Answer{}
	for _, name := range Versioned() {
		versions[name] = said(name + " version 7.0")
	}
	for host, want := range cases {
		tooling := AiTooling{Tools: aitools.Facts{Host: host}}
		want = slices.Concat(want, names(AiToolLines(tooling)), []string{guards.Name})
		findings := Findings(Facts{Host: host, Versions: versions, AiTooling: tooling, RuntimeDir: machine.RuntimeDir{UID: 1000}})
		if got := names(findings); !slices.Equal(got, want) {
			t.Errorf("%+v: lines = %q\nwant %q", host, got, want)
		}
	}
}

func TestEveryAnswerReachesItsOwnLine(t *testing.T) {
	t.Parallel()
	facts := Facts{
		Host:           machine.Host{OS: machine.Darwin},
		Versions:       map[string]machine.Answer{},
		PodmanInfo:     said("6.2.0"),
		PodmanMachines: said("one"),
		Formulae:       said("docker-compose"),
		Casks:          said("orbstack"),
		PathDuplicates: machine.Answer{Found: true, ExitCode: 2, Stdout: "/a/foo"},
		NpmRogue:       npmrogue.Found{Problem: "no node"},
		PythonRetired:  pythonretired.Found{Unanswered: []string{"uv: no"}},
		DumpHost:       said("h-nn\n"),
	}
	for _, name := range Versioned() {
		facts.Versions[name] = said("this is " + name)
	}
	facts.Versions["podman"] = said("podman version 6.1.0")
	text, _ := Whole(Findings(facts))
	for _, want := range []string{
		"OK   bash - this is bash\n", "OK   git - this is git\n", "OK   podman - podman version 6.1.0; selected engine 6.2.0 reachable\n",
		"OK   podman-compose - this is podman-compose\n", "OK   just - this is just\n", "OK   uv - this is uv\n",
		"OK   mise - this is mise\n", "OK   brew - this is brew\n", "WARN brew-docker - Homebrew has docker-compose orbstack",
		"OK   gcloud - this is gcloud\n", "OK   pnpm - this is pnpm\n", "OK   npm - this is npm\n", "OK   rustc - this is rustc\n",
		"WARN PATH - duplicate command names found\n/a/foo\n", "node versions of mise: no node\n", "retired Python tools: uv: no\n",
		"OK   dump-host - restores from dump/h-nn\n",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report = %q\nwant %q in it", text, want)
		}
	}
	linux := Facts{
		Host: machine.Host{OS: machine.Linux, WSL: true}, WindowsSDKs: []string{"c/gcloud.cmd"},
		PathWindows: machine.Answer{Found: true, ExitCode: 2, Stdout: "/mnt/c/x"}, Zsh: true, LoginShell: "/bin/zsh",
		Clipboard: machine.Clipboard{Installed: true},
	}
	text, _ = Whole(Findings(linux))
	for _, want := range []string{
		"Windows has /mnt/c/gcloud.cmd", "leaking into PATH\n/mnt/c/x\n", "login shell /bin/zsh", "WAYLAND_DISPLAY/XDG_RUNTIME_DIR missing",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("report = %q\nwant %q in it", text, want)
		}
	}
}

func TestAnOldBuildWarnsOnceAndTheRunGoesOn(t *testing.T) {
	t.Parallel()
	for _, matches := range []bool{true, false} {
		if findings := Freshness("", matches); findings != nil {
			t.Errorf("without --source = %+v, want no line: nothing was claimed", findings)
		}
	}
	if findings := Freshness(".", true); findings != nil {
		t.Errorf("a build that matches = %+v, want no line", findings)
	}
	findings := Freshness(".", false)
	if len(findings) != 1 || findings[0].Line.Level != report.Warn || findings[0].Line.Name != "doctor-build" {
		t.Errorf("an old build = %+v, want one WARN doctor-build", findings)
	}
}

func TestOnlyAnErrorFailsTheWholeReportAndAWarningFailsOneCheck(t *testing.T) {
	t.Parallel()
	cases := []struct {
		level        report.Level
		line         string
		summary      string
		whole, alone int
	}{
		{report.OK, "OK   x - y\n    note\n", "Doctor summary: ok=1 warn=0 err=0 info=0\n", 0, 0},
		{report.Info, "INFO x - y\n    note\n", "Doctor summary: ok=0 warn=0 err=0 info=1\n", 0, 0},
		{report.Warn, "WARN x - y\n    note\n", "Doctor summary: ok=0 warn=1 err=0 info=0\n", 0, 1},
		{report.Err, "ERR  x - y\n    note\n", "Doctor summary: ok=0 warn=0 err=1 info=0\n", 1, 1},
	}
	for _, c := range cases {
		findings := []machine.Finding{{Line: report.Line{Level: c.level, Name: "x", Detail: "y"}, Notes: []string{"    note"}}}
		if text, exit := Whole(findings); text != c.line+c.summary || exit != c.whole {
			t.Errorf("Whole(%v) = %q, %d", c.level, text, exit)
		}
		if text, exit := OneCheck(findings); text != c.line || exit != c.alone {
			t.Errorf("OneCheck(%v) = %q, %d", c.level, text, exit)
		}
	}
}
