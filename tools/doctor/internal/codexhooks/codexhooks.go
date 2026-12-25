// Package codexhooks finds the hooks of Codex plugins that open a window and
// steal the focus on Windows.
//
// Codex runs a plugin hook that has no `commandWindows` through
// `pwsh -Command`. When the command is the path of a script, pwsh hands it to
// the shell of Windows, which opens the file with its file association
// (Git Bash or an editor) on every event. A command that starts an
// interpreter does not do that.
//
// The package is pure: values in, lines out.
package codexhooks

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// Name is what the lines of this check are named, and the name of the check.
const Name = "codex-plugin-hooks"

// interpreters are the commands that open the script themselves.
func interpreters() []string {
	return []string{
		"node", "bun", "bunx", "npx", "deno", "python", "python3", "py", "uv",
		"bash", "sh", "zsh", "powershell", "pwsh", "cmd",
	}
}

func scriptSuffixes() []string { return []string{".sh", ".bash", ".py", ".rb", ".pl"} }

// Facts is what the shell read about Codex on this machine.
type Facts struct {
	// Listing is the answer of `codex plugin list --json`.
	Listing machine.Answer
	Files   []File
}

// Cache is the folder with the plugins that Codex fetched, as
// <marketplace>/<plugin>/<version>, below the home that CODEX_HOME names or
// the usual one.
func Cache(codexHome, home string) string {
	if codexHome == "" {
		codexHome = home + "/.codex"
	}
	return codexHome + "/plugins/cache"
}

// Places are the two where a version of a plugin keeps its hooks, as patterns
// below the cache.
func Places() []string { return []string{"*/*/*/hooks/hooks.json", "*/*/*/hooks.json"} }

// File is the hooks file of one cached version of a plugin.
type File struct {
	Marketplace string
	Plugin      string
	// Path is how the file is named to the operator.
	Path string
	Text []byte
	// Problem says why the file could not be read.
	Problem string
}

// FileAt is the hooks file at a path below the cache.
func FileAt(name string, text []byte, problem string) File {
	marketplace, rest, _ := strings.Cut(name, "/")
	plugin, _, _ := strings.Cut(rest, "/")
	return File{Marketplace: marketplace, Plugin: plugin, Path: name, Text: text, Problem: problem}
}

// Report judges the hooks of every plugin that Codex has installed and
// enabled. A cached copy of another plugin does nothing.
func Report(host machine.Host, facts Facts) []machine.Finding {
	if host.OS != machine.Windows {
		return one(report.Info, "not Windows; Codex runs these hooks through sh")
	}
	if !facts.Listing.Found {
		return one(report.Info, "codex not on PATH; skipped")
	}
	enabled, err := enabledPlugins(facts.Listing)
	if err != nil {
		return one(report.Warn, "no hook was checked: cannot read `codex plugin list --json`: "+err.Error())
	}
	var findings []machine.Finding
	named := map[string]bool{}
	files := slices.SortedStableFunc(slices.Values(facts.Files), func(a, b File) int {
		return slices.Compare(strings.Split(a.Path, "/"), strings.Split(b.Path, "/"))
	})
	for _, file := range files {
		plugin := file.Plugin + "@" + file.Marketplace
		if !enabled[plugin] {
			continue
		}
		events, err := eventsThatOpenAWindow(file)
		if err != nil {
			findings = append(findings, one(report.Warn,
				fmt.Sprintf("cannot read the hooks of %s in %s: %v", plugin, file.Path, err))...)
			continue
		}
		if len(events) == 0 || named[plugin] {
			continue
		}
		named[plugin] = true
		findings = append(findings, one(report.Warn, fmt.Sprintf(
			"%s runs script files with no commandWindows (%s); Codex on Windows opens them in a window. "+
				"Add it to codexBanned in tools/doctor/internal/plugins/egm.go and run `just deploy`, "+
				"or ask its author for commandWindows",
			plugin, strings.Join(events, ", ")))...)
	}
	if len(findings) == 0 {
		return one(report.OK, "no enabled Codex plugin hook opens a window")
	}
	return findings
}

func one(level report.Level, detail string) []machine.Finding {
	return []machine.Finding{{Line: report.Line{Level: level, Name: Name, Detail: detail}}}
}

func enabledPlugins(answer machine.Answer) (map[string]bool, error) {
	if !answer.Worked() {
		return nil, errors.New(answer.Failure())
	}
	var listing struct {
		Installed []struct {
			ID      string `json:"pluginId"`
			Enabled bool   `json:"enabled"`
		} `json:"installed"`
	}
	if err := json.Unmarshal([]byte(answer.Stdout), &listing); err != nil {
		return nil, err
	}
	if listing.Installed == nil {
		return nil, errors.New("it has no `installed` list")
	}
	enabled := map[string]bool{}
	for _, plugin := range listing.Installed {
		enabled[plugin.ID] = plugin.Enabled
	}
	return enabled, nil
}

// eventsThatOpenAWindow lists the events with a hook that runs a file
// directly and has no command for Windows. It reads a `{"hooks": {...}}` file
// and a bare map of events.
func eventsThatOpenAWindow(file File) ([]string, error) {
	if file.Problem != "" {
		return nil, errors.New(file.Problem)
	}
	var events map[string]json.RawMessage
	if err := json.Unmarshal(file.Text, &events); err != nil {
		return nil, err
	}
	if wrapped, ok := events["hooks"]; ok {
		events = nil
		if err := json.Unmarshal(wrapped, &events); err != nil {
			return nil, err
		}
	}
	var found []string
	for event, text := range events {
		if !strings.HasPrefix(string(text), "[") {
			continue
		}
		var groups []struct {
			Hooks []struct {
				Command        string `json:"command"`
				CommandWindows string `json:"commandWindows"`
			} `json:"hooks"`
		}
		if err := json.Unmarshal(text, &groups); err != nil {
			return nil, fmt.Errorf("%s: %w", event, err)
		}
		for _, group := range groups {
			for _, hook := range group.Hooks {
				if hook.CommandWindows == "" && runsFileDirectly(hook.Command) {
					found = append(found, event)
				}
			}
		}
	}
	slices.Sort(found)
	return slices.Compact(found), nil
}

// runsFileDirectly says that the first word of a command is a file, and not
// an interpreter or a command on PATH.
func runsFileDirectly(command string) bool {
	word := firstWord(command)
	name := strings.ToLower(word[strings.LastIndexAny(word, `\/`)+1:])
	if slices.Contains(interpreters(), strings.TrimSuffix(name, ".exe")) {
		return false
	}
	if strings.ContainsAny(word, `\/`) || strings.HasPrefix(word, "$") {
		return true
	}
	return slices.ContainsFunc(scriptSuffixes(), func(suffix string) bool {
		return strings.HasSuffix(name, suffix)
	})
}

func firstWord(command string) string {
	text := strings.TrimSpace(command)
	if quoted, ok := strings.CutPrefix(text, `"`); ok {
		word, _, _ := strings.Cut(quoted, `"`)
		return word
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return ""
	}
	return words[0]
}
