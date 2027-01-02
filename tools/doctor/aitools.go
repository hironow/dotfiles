package main

import (
	"path/filepath"

	"github.com/hironow/dotfiles/tools/doctor/internal/aitools"
	"github.com/hironow/dotfiles/tools/doctor/internal/diagnosis"
	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// aiTooling reads what the check ai-tools is about, and runs the checkers of
// the agents that are here.
func (d *doctor) aiTooling() diagnosis.AiTooling {
	var onPath []string
	for _, cli := range diagnosis.AgentClis() {
		if d.has(cli) {
			onPath = append(onPath, cli)
		}
	}
	return diagnosis.AiTooling{
		Tools: d.aiTools(), OnPath: onPath, CodexHooks: d.codexHooks(),
		Checked: d.checked(diagnosis.AgentCheckers(d.host, filepath.ToSlash(d.root), onPath)),
	}
}

func (d *doctor) aiTools() aitools.Facts {
	rtk, headroom := d.copies("rtk"), d.copies("headroom")
	store := filepath.Join(d.home, skills.Store)
	facts := aitools.Facts{
		Host: d.host, Home: d.home, Env: d.environ, Rtk: rtk, Headroom: headroom,
		RtkHelp:           d.ask(rtk.First(), "--help"),
		RtkTelemetry:      d.ask(rtk.First(), "telemetry", "status"),
		HeadroomTelemetry: d.ask(headroom.First(), "telemetry", "--json"),
		HeadroomProxyHelp: d.ask(headroom.First(), "proxy", "--help"),
		RtkExtension:      d.text(d.path(aitools.RtkExtension)),
		PiExtensions:      d.filesOf(filepath.Join(homes.PiAgent(d.environ, d.home), "extensions"), aitools.PiExtensions()),
		Mise:              d.miseConfig(),
		Skills: aitools.SkillsStore{
			Declaration: d.text(d.path(skills.Declaration)),
			Held:        d.foldersOf(store, d.names(store)),
		},
		Jev: d.ask(d.path(aitools.Jev(d.host)), "facts", "--json", "--source", d.path(aitools.JevSource)),
	}
	for _, name := range aitools.TelemetryVariables() {
		value, set, err := d.persisted.Get(port.User, name)
		if err != nil {
			facts.UnreadableUserEnv = append(facts.UnreadableUserEnv, name)
			continue
		}
		if set {
			facts.UserEnv = append(facts.UserEnv, name+"="+value)
		}
	}
	for _, name := range aitools.CodexFiles() {
		facts.CodexFiles = append(facts.CodexFiles, d.text(filepath.Join(homes.CodexHome(d.environ, d.home), name)))
	}
	facts.ClaudeHomes, facts.HomesProblem = d.claudeHomes()
	facts.GitBash = d.gitBash(aitools.ConfiguredGitBash(d.environ, facts.ClaudeHomes))
	return facts
}

// copies are those of a tool on PATH, and the one mise would run.
func (d *doctor) copies(tool string) aitools.Copies {
	copies := aitools.Copies{Paths: d.everyOnPath(tool), MiseWhich: d.ask("mise", "which", tool)}
	copies.Version = d.ask(copies.First(), "--version")
	return copies
}

// everyOnPath are all copies of a tool on PATH, in its order, and not only
// the first one, which this shell would run.
func (d *doctor) everyOnPath(tool string) []string {
	var files []string
	for _, folder := range filepath.SplitList(d.env("PATH")) {
		for _, name := range aitools.FileNames(tool) {
			file := filepath.Join(folder, name)
			if info, err := d.files.Stat(file); err == nil && info.Executable {
				files = append(files, file)
				break // The other names in a folder belong to the same install.
			}
		}
	}
	return aitools.Distinct(d.host, files)
}

func (d *doctor) miseConfig() aitools.MiseConfig {
	place := filepath.FromSlash(aitools.MisePlace(d.environ, d.home))
	return aitools.MiseConfig{
		Place: place, Live: d.text(place), Folder: d.target(filepath.Dir(place)), File: d.target(place),
		Tracked:  d.ask("git", "-C", d.root, "show", aitools.TrackedMiseConfig),
		Checkout: d.text(d.path(aitools.MiseConfigSource)),
	}
}

// target is where a path really is, or nothing when that cannot be followed.
func (d *doctor) target(place string) string {
	target, err := d.files.Target(place)
	if err != nil {
		return ""
	}
	return target
}

// claudeHomes are the declared Claude homes that exist here.
func (d *doctor) claudeHomes() (found []aitools.ClaudeHome, problem string) {
	raw, err := d.files.ReadFile(d.path(homes.Declaration))
	if err != nil {
		return nil, err.Error()
	}
	declared, err := homes.Declared(raw, homes.Claude)
	if err != nil {
		return nil, err.Error()
	}
	for _, folder := range d.foldersOf(d.home, declared) {
		found = append(found, aitools.ClaudeHome{
			Folder: folder, Settings: d.text(filepath.Join(d.home, folder, "settings.json")),
		})
	}
	return found, ""
}

// foldersOf are those of the names below a place that lead to a folder.
func (d *doctor) foldersOf(place string, names []string) []string {
	var found []string
	for _, name := range names {
		if d.look(filepath.Join(place, name)).IsDir {
			found = append(found, name)
		}
	}
	return found
}

// filesOf are those of the names below a place that lead to a file.
func (d *doctor) filesOf(place string, names []string) []string {
	var found []string
	for _, name := range names {
		if info := d.look(filepath.Join(place, name)); info.Exists && !info.IsDir {
			found = append(found, name)
		}
	}
	return found
}

// text reads a file. That it is not there is no problem of its own.
func (d *doctor) text(place string) aitools.Text {
	info, err := d.files.Stat(place)
	if err != nil {
		return aitools.Text{Problem: err.Error()}
	}
	if !info.Exists {
		return aitools.Text{}
	}
	body, err := d.files.ReadFile(place)
	if err != nil {
		return aitools.Text{Problem: err.Error()}
	}
	return aitools.Text{Body: body}
}

// gitBash looks for the Git Bash that a Claude Code would run which is told
// this one.
func (d *doctor) gitBash(configured string) aitools.GitBash {
	bash := aitools.GitBash{Configured: configured, Git: d.where("git"), Sh: d.where("sh"), Home: d.home}
	bash.Existing = d.filesOf("", bash.Places())
	return bash
}

// gitBashToSet is what harden-env writes for the User, or nothing. A value that
// a person set must stay, so a registry that cannot be read is an error.
func (d *doctor) gitBashToSet() (string, error) {
	user, _, err := d.persisted.Get(port.User, aitools.GitBashVariable)
	if err != nil {
		return "", err
	}
	// A value of the Machine reaches Claude Code too.
	shared, _, err := d.persisted.Get(port.Machine, aitools.GitBashVariable)
	if err != nil {
		return "", err
	}
	return d.gitBash(shared).ToSet(user), nil
}
