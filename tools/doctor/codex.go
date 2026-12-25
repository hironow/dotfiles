package main

import (
	"fmt"
	"path"
	"path/filepath"

	"github.com/hironow/dotfiles/tools/doctor/internal/codexhooks"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

// codexPluginHooks reports the hooks of Codex plugins that open a window.
func (d *doctor) codexPluginHooks() []machine.Finding {
	return codexhooks.Report(d.host, d.codexHookFacts())
}

// codexHookFacts asks Codex for its plugins and reads their hooks. On another
// OS these hooks open no window, so nothing is asked there.
func (d *doctor) codexHookFacts() codexhooks.Facts {
	if d.host.OS != machine.Windows || !d.has("codex") {
		return codexhooks.Facts{}
	}
	facts := codexhooks.Facts{Installed: true, Files: d.codexHookFiles()}
	out := d.run("codex", "plugin", "list", "--json")
	if out.ExitCode != 0 {
		facts.Problem = fmt.Sprintf("exit %d: %s", out.ExitCode, firstLine(out.Combined()))
	}
	facts.Listing = []byte(out.Stdout)
	return facts
}

// codexHookFiles reads the hooks of every plugin version in Codex's cache,
// <marketplace>/<plugin>/<version>. A plugin keeps them in one of two places.
func (d *doctor) codexHookFiles() []codexhooks.File {
	home := d.env("CODEX_HOME")
	if home == "" {
		home = filepath.Join(d.home, ".codex")
	}
	cache := filepath.Join(home, "plugins", "cache")
	var files []codexhooks.File
	for _, marketplace := range d.names(cache) {
		for _, plugin := range d.names(filepath.Join(cache, marketplace)) {
			for _, version := range d.names(filepath.Join(cache, marketplace, plugin)) {
				for _, place := range []string{"hooks/hooks.json", "hooks.json"} {
					name := path.Join(marketplace, plugin, version, place)
					if !exists(d.files, filepath.Join(cache, name)) {
						continue
					}
					file := codexhooks.File{Marketplace: marketplace, Plugin: plugin, Path: name}
					text, err := d.files.ReadFile(filepath.Join(cache, name))
					if err != nil {
						file.Problem = err.Error()
					}
					file.Text = text
					files = append(files, file)
				}
			}
		}
	}
	return files
}

// names lists a folder. What is not a folder has no names.
func (d *doctor) names(folder string) []string {
	names, err := d.files.ListDir(folder)
	if err != nil {
		return nil
	}
	return names
}
