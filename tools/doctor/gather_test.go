package main

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/diagnosis"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

func TestEveryVersionOfALinuxMachineIsReported(t *testing.T) {
	t.Parallel()
	r := newRig(map[string]string{"/mnt/c/Users/x/AppData/Local/Google/Cloud SDK/google-cloud-sdk/bin/gcloud.cmd": ""})
	r.environ = []string{"SHELL=/usr/bin/zsh"}
	for _, name := range []string{"git", "just", "uv", "mise", "pnpm", "npm", "rustc", "podman", "podman-compose", "zsh"} {
		r.commands.Install(name, fake.Reply{Stdout: name + " version 7.1\nmore\n"})
	}
	r.commands.Answer("podman", []string{"info", "--format", "{{.Version.Version}}"}, fake.Reply{Stdout: "6.2.0\n"})
	r.commands.Install("bash", fake.Reply{Stdout: "h-nn\n"})
	byName := linesOf(r.doctor)
	for _, name := range []string{"git", "just", "uv", "mise", "pnpm", "npm", "rustc", "podman-compose"} {
		wants(t, byName, name, report.OK, name+" version 7.1")
	}
	wants(t, byName, "podman", report.OK, "selected engine 6.2.0")
	wants(t, byName, "zsh", report.OK, "/usr/bin/zsh")
	wants(t, byName, "dump-host", report.OK, "dump/h-nn")
	wants(t, byName, "PATH", report.OK, "no duplicate")
	wants(t, byName, "gcloud", report.Warn, "missing")
	if lines := byName["PATH-windows"]; lines != nil {
		t.Errorf("PATH-windows = %v, want no line outside WSL", lines)
	}

	r.host.WSL = true
	byName = linesOf(r.doctor)
	wants(t, byName, "gcloud", report.Info, "Windows has /mnt/c/Users/x/AppData")
	wants(t, byName, "PATH-windows", report.OK, "no /mnt")
	wants(t, byName, "wsl-clipboard", report.Warn, "wl-copy/wl-paste missing")
}

func TestTheClipboardOfAWslSessionIsLookedForWhereItsVariablesSay(t *testing.T) {
	t.Parallel()
	r := newRig(map[string]string{"/run/user/1000/wayland-0": ""})
	r.host.WSL = true
	r.commands.Install("wl-copy", fake.Reply{})
	r.environ = []string{"WAYLAND_DISPLAY=wayland-0", "XDG_RUNTIME_DIR=/run/user/1000"}
	wants(t, linesOf(r.doctor), "wsl-clipboard", report.Warn, "missing")
	r.commands.Install("wl-paste", fake.Reply{})
	wants(t, linesOf(r.doctor), "wsl-clipboard", report.OK, "socket present")
}

func TestTheRuntimeDirectoryOfAWslUserIsLookedForByTheirID(t *testing.T) {
	t.Parallel()
	r := newRig(map[string]string{"/run/user/1000/bus": ""})
	r.host.WSL = true
	r.uid = 1000
	wants(t, linesOf(r.doctor), "wsl-runtime-dir", report.OK, "/run/user/1000")
	r.uid = 1001
	wants(t, linesOf(r.doctor), "wsl-runtime-dir", report.Warn, "/run/user/1001 is missing")
}

func TestAMacIsAskedForItsHomebrewPackages(t *testing.T) {
	t.Parallel()
	r := newRig(nil)
	r.host.OS = machine.Darwin
	byName := linesOf(r.doctor)
	wants(t, byName, "brew", report.Warn, "missing")
	if lines := byName["brew-docker"]; lines != nil {
		t.Errorf("brew-docker = %v, want no line: there is no package list to read", lines)
	}
	r.commands.Install("brew", fake.Reply{Stdout: "Homebrew 5.0.0", ExitCode: 1})
	wants(t, linesOf(r.doctor), "brew-docker", report.Warn, "unchecked")
	r.commands.Install("brew", fake.Reply{Stdout: "docker\n"})
	wants(t, linesOf(r.doctor), "brew-docker", report.Warn, "brew uninstall --cask docker")
}

func TestAToolThatDoesNotWorkIsNeverAllRight(t *testing.T) {
	t.Parallel()
	levels := map[string]report.Level{
		"bash": report.Err, "git": report.Err, "podman": report.Err, "podman-compose": report.Err,
		"just": report.Warn, "uv": report.Warn, "mise": report.Warn, "brew": report.Warn,
		"gcloud": report.Warn, "pnpm": report.Warn, "npm": report.Warn, "rustc": report.Warn,
	}
	for name, broken := range map[string]struct {
		reply fake.Reply
		why   string
	}{
		"it fails":        {fake.Reply{Stderr: "it requires Xcode", ExitCode: 72}, "does not work: exit 72: it requires Xcode"},
		"it does not end": {fake.Reply{Hangs: true}, "deadline exceeded"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			synctest.Test(t, func(t *testing.T) {
				r := newRig(nil)
				r.host.OS = machine.Darwin
				for _, tool := range diagnosis.Versioned() {
					r.commands.Install(tool, broken.reply)
				}
				byName := linesOf(r.doctor)
				for _, tool := range diagnosis.Versioned() {
					why := broken.why
					if tool == "podman" || tool == "podman-compose" {
						why = "" // They say it in words of their own.
					}
					wants(t, byName, tool, levels[tool], why)
				}
			})
		})
	}
}

func TestAToolThatHangsIsGivenUpInTime(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		r := newRig(nil)
		r.commands.Install("slow", fake.Reply{Hangs: true})
		started := time.Now()
		if answer := r.ask("slow", "--version"); answer.ExitCode != 127 || answer.Stderr == "" {
			t.Errorf("a question that hangs gives %+v", answer)
		}
		if took := time.Since(started); took != time.Minute {
			t.Errorf("a question takes %s, want a minute", took)
		}
		started = time.Now()
		checked := r.checked([]diagnosis.Checker{{Program: "slow"}})
		if answer := checked[0].Answer; answer.ExitCode != 127 || answer.Stderr == "" {
			t.Errorf("a checker that hangs gives %+v", answer)
		}
		// It asks many tools itself, and agent-plugins stops after 240 s.
		if took := time.Since(started); took != 5*time.Minute {
			t.Errorf("a checker takes %s, want five minutes", took)
		}
		r.host.OS = machine.Windows
		r.commands.Install("codex", fake.Reply{Hangs: true})
		started = time.Now()
		if listing := r.codexHooks().Listing; listing.ExitCode != 127 {
			t.Errorf("a Codex that hangs gives %+v", listing)
		}
		if took := time.Since(started); took != 5*time.Minute {
			t.Errorf("the plugins of Codex take %s, want five minutes", took)
		}
	})
}
