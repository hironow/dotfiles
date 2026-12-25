package main

import (
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

func TestEveryVersionOfALinuxMachineIsReported(t *testing.T) {
	t.Parallel()
	r := newRig(map[string]string{"/mnt/c/Users/x/AppData/Local/Google/Cloud SDK/google-cloud-sdk/bin/gcloud.cmd": ""})
	r.env = func(name string) string { return map[string]string{"SHELL": "/usr/bin/zsh"}[name] }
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
	r.env = func(name string) string {
		return map[string]string{"WAYLAND_DISPLAY": "wayland-0", "XDG_RUNTIME_DIR": "/run/user/1000"}[name]
	}
	wants(t, linesOf(r.doctor), "wsl-clipboard", report.Warn, "missing")
	r.commands.Install("wl-paste", fake.Reply{})
	wants(t, linesOf(r.doctor), "wsl-clipboard", report.OK, "socket present")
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
