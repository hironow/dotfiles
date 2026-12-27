package main

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"time"

	"github.com/hironow/dotfiles/tools/doctor/internal/codexhooks"
	"github.com/hironow/dotfiles/tools/doctor/internal/diagnosis"
	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// doctor is the shell: it reads this machine through the ports and hands what
// it read to the core. Every judgement lives in internal/, never here.
type doctor struct {
	commands  port.Commands
	files     port.Files
	persisted port.PersistedEnv
	hooks     port.Hooks
	// root is the checkout doctor reports about: where its scripts, its
	// built child tools and the declared configuration live.
	root string
	home string
	host machine.Host
	// uid is the user who runs doctor; Windows has none.
	uid int
	// environ is the environment of this run, as NAME=value.
	environ []string
}

func (d *doctor) env(name string) string { return homes.Value(d.environ, name) }

func newDoctor(root string) *doctor {
	home, _ := os.UserHomeDir()
	// Only Linux has this file.
	kernel, _ := os.ReadFile("/proc/sys/kernel/osrelease")
	return &doctor{
		commands:  system.Commands{},
		files:     system.Files{},
		persisted: system.PersistedEnv{},
		hooks:     system.Hooks{},
		root:      root,
		home:      home,
		host:      machine.HostOf(runtime.GOOS, string(kernel)),
		uid:       os.Getuid(),
		environ:   homes.Readable(runtime.GOOS, os.Environ()),
	}
}

const (
	// answerLimit is the time a tool may take for one question.
	answerLimit = 60 * time.Second
	// checkerLimit is that of a checker, which asks many tools itself, and of
	// Codex, which can take over a minute to name its plugins while others
	// ask it too. agent-plugins stops by itself before (checkBudget).
	checkerLimit = 300 * time.Second
)

func (d *doctor) ask(name string, args ...string) machine.Answer {
	return d.askWithin(answerLimit, name, args...)
}

// askWithin runs a tool and returns what it said. A tool that is not there,
// could not start or took too long answers with an exit code of its own, so
// nothing mistakes it for a tool that ran.
func (d *doctor) askWithin(limit time.Duration, name string, args ...string) machine.Answer {
	if _, err := d.commands.Look(name); err != nil {
		return machine.Answer{ExitCode: 127, Stderr: err.Error()}
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	out, err := d.commands.Run(ctx, name, args...)
	if err != nil {
		return machine.Answer{Found: true, ExitCode: 127, Stderr: err.Error()}
	}
	return machine.Answer{Found: true, ExitCode: out.ExitCode, Stdout: out.Stdout, Stderr: out.Stderr}
}

// where is the full path of a tool on PATH, or nothing.
func (d *doctor) where(name string) string {
	place, err := d.commands.Look(name)
	if err != nil {
		return ""
	}
	return place
}

// has says whether every one of these tools is on PATH.
func (d *doctor) has(names ...string) bool {
	for _, name := range names {
		if _, err := d.commands.Look(name); err != nil {
			return false
		}
	}
	return true
}

func (d *doctor) path(parts ...string) string {
	return filepath.Join(append([]string{d.root}, parts...)...)
}

// look says what a path leads to. One that cannot be read counts as absent,
// exactly as the shell's `[ -e ]` has it.
func (d *doctor) look(name string) port.FileInfo {
	info, err := d.files.Stat(name)
	if err != nil {
		return port.FileInfo{}
	}
	return info
}

// exists says whether a path is there at all.
func (d *doctor) exists(name string) bool { return d.look(name).Exists }

// names lists a folder. What is not a folder has no names.
func (d *doctor) names(folder string) []string {
	names, err := d.files.ListDir(folder)
	if err != nil {
		return nil
	}
	return names
}

// matches are the paths below a folder that one of the patterns names.
func (d *doctor) matches(folder string, patterns []string) []string {
	var found []string
	for _, pattern := range patterns {
		names, err := d.files.Glob(folder, pattern)
		if err != nil {
			continue
		}
		found = append(found, names...)
	}
	return found
}

// facts reads everything the report is about.
func (d *doctor) facts() diagnosis.Facts {
	facts := diagnosis.Facts{
		Host:           d.host,
		Versions:       map[string]machine.Answer{},
		PodmanInfo:     d.ask("podman", "info", "--format", "{{.Version.Version}}"),
		PodmanMachines: d.ask("podman", "machine", "list", "--format", "{{.Name}}"),
		Formulae:       d.ask("brew", "list", "--formula", "-1"),
		Casks:          d.ask("brew", "list", "--cask", "-1"),
		WindowsSDKs:    d.matches("/mnt", machine.WindowsSDKPlaces()),
		PathDuplicates: d.ask("just", "validate-path-duplicates"),
		Zsh:            d.has("zsh"),
		LoginShell:     d.env("SHELL"),
		RuntimeDir:     d.runtimeDir(),
		Clipboard:      d.clipboard(),
		NpmRogue:       d.npmRogue(),
		PythonRetired:  d.pythonRetired(),
		DumpHost:       d.ask("bash", d.path("scripts", "dump_host.sh"), "resolve-restore", ""),
		AiTooling:      d.aiTooling(),
		Guards:         d.guards(),
		Checked:        d.checked(diagnosis.Checkers(d.host, filepath.ToSlash(d.root), d.env("CA_DOCTOR_OFFLINE"))),
	}
	for _, name := range diagnosis.Versioned() {
		facts.Versions[name] = d.ask(name, "--version")
	}
	if d.host.WSL {
		facts.PathWindows = d.ask("just", "validate-path-windows")
	}
	if d.host.OS == machine.Windows {
		facts.Windows = d.windows()
	}
	return facts
}

func (d *doctor) runtimeDir() machine.RuntimeDir {
	dir := machine.RuntimeDir{UID: d.uid}
	dir.Present = d.exists(dir.Path())
	return dir
}

func (d *doctor) clipboard() machine.Clipboard {
	clipboard := machine.Clipboard{
		Installed:      d.has("wl-copy", "wl-paste"),
		WaylandDisplay: d.env("WAYLAND_DISPLAY"),
		RuntimeDir:     d.env("XDG_RUNTIME_DIR"),
	}
	clipboard.SocketPresent = d.exists(clipboard.SocketPath())
	return clipboard
}

// checked runs every checker that is a tool of its own.
func (d *doctor) checked(checkers []diagnosis.Checker) []diagnosis.Checked {
	var checked []diagnosis.Checked
	for _, checker := range checkers {
		checked = append(checked, diagnosis.Checked{
			Checker: checker,
			Answer:  d.askWithin(checkerLimit, filepath.FromSlash(checker.Program), checker.Args...),
		})
	}
	return checked
}

// codexHooks asks Codex for its plugins and reads the hooks of those in its
// cache. On another OS these hooks open no window, so nothing is asked there.
func (d *doctor) codexHooks() codexhooks.Facts {
	if d.host.OS != machine.Windows {
		return codexhooks.Facts{}
	}
	facts := codexhooks.Facts{Listing: d.askWithin(checkerLimit, "codex", "plugin", "list", "--json")}
	cache := codexhooks.Cache(homes.CodexHome(d.environ, d.home))
	for _, name := range d.matches(cache, codexhooks.Places()) {
		text, err := d.files.ReadFile(path.Join(cache, name))
		problem := ""
		if err != nil {
			problem = err.Error()
		}
		facts.Files = append(facts.Files, codexhooks.FileAt(name, text, problem))
	}
	return facts
}
