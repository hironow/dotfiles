package aitools

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// ClaudeHome is a Claude home of this machine and its settings.json.
type ClaudeHome struct {
	Folder   string
	Settings Text
}

// settings is the part of a home's settings.json that these checks read.
type settings struct {
	folder string
	// text is the whole file.
	text  string
	env   []string
	hooks []hook
}

type hook struct {
	Command string `json:"command"`
	Args    any    `json:"args"`
}

// settingsOf reads the settings of every home. A home whose file cannot be
// read is named, and nothing else is claimed about it.
func settingsOf(found []ClaudeHome) (read []settings, unreadable []machine.Finding) {
	for _, home := range found {
		settings, err := home.read()
		if err != nil {
			unreadable = append(unreadable, one(report.Warn, "claude-settings",
				fmt.Sprintf("cannot read ~/%s/settings.json: %v", home.Folder, err))...)
			continue
		}
		read = append(read, settings)
	}
	return read, unreadable
}

func (h ClaudeHome) read() (settings, error) {
	if h.Settings.Problem != "" {
		return settings{}, fmt.Errorf("%s", h.Settings.Problem)
	}
	read := settings{folder: h.Folder, text: string(h.Settings.Body)}
	if h.Settings.Body == nil {
		return read, nil
	}
	var file struct {
		Env   map[string]any `json:"env"`
		Hooks map[string][]struct {
			Hooks []hook `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(h.Settings.Body, &file); err != nil {
		return settings{}, err
	}
	for name, value := range file.Env {
		read.env = append(read.env, fmt.Sprintf("%s=%v", name, value))
	}
	for _, blocks := range file.Hooks {
		for _, block := range blocks {
			read.hooks = append(read.hooks, block.Hooks...)
		}
	}
	return read, nil
}

// runsRtk knows the script of a home that dotfiles wires, and agent-hook,
// which runs the same hook in the exec form through the home's stable link.
func (h hook) runsRtk() bool {
	if strings.Contains(h.Command, "rtk-hook-claude") {
		return true
	}
	program := strings.TrimSuffix(strings.ReplaceAll(h.Command, `\`, "/"), ".exe")
	args, _ := h.Args.([]any)
	return strings.HasSuffix(program, "/agent-hook") && slices.Equal(args, []any{"claude", "pre", "--hook", "rtk"})
}

func rtkHook(claude []settings) []machine.Finding {
	const name = "claude-rtk-hook"
	var unhooked []string
	for _, home := range claude {
		if !slices.ContainsFunc(home.hooks, hook.runsRtk) {
			unhooked = append(unhooked, home.folder)
		}
	}
	switch {
	case len(claude) == 0:
		return one(report.Info, name, "this machine has no Claude home whose settings can be read")
	case len(unhooked) > 0:
		return one(report.Warn, name, "missing in ~/"+strings.Join(unhooked, ", ~/")+": "+syncFor(unhooked...))
	}
	return one(report.OK, name, fmt.Sprintf("in %d Claude home(s)", len(claude)))
}

// CodexFiles are the files in Codex's home into which `headroom init` and
// `headroom wrap` write.
func CodexFiles() []string { return []string{"hooks.json", "config.toml"} }

// routesClaude says that headroom leads a plain claude through its proxy: it
// leaves its marker, or an address on this machine.
func (s settings) routesClaude() bool {
	address := homes.Value(s.env, "ANTHROPIC_BASE_URL")
	return strings.HasPrefix(address, "http://127.0.0.1") || strings.HasPrefix(address, "http://localhost") ||
		strings.Contains(s.text, "headroom-init-claude")
}

func routesCodex(file Text) bool {
	text := string(file.Body)
	return strings.Contains(text, "headroom-init-codex") || strings.Contains(text, "# --- Headroom init provider ---")
}

// headroomRouting: j-cc is the only way through headroom
// (docs/runbook/jev-launchers.md).
func (f Facts) headroomRouting(claude []settings) []machine.Finding {
	const name = "headroom-routing"
	codex := homes.CodexHome(f.Env, f.Home)
	standard := path.Join(f.Home, ".codex")
	if path.Clean(codex) == standard ||
		f.Host.OS == machine.Windows && strings.EqualFold(windowsPath(codex), windowsPath(standard)) {
		codex = "~/.codex"
	}
	var findings []machine.Finding
	var codexHooks, codexConfig bool
	for i, file := range f.CodexFiles {
		if file.Problem != "" {
			findings = append(findings, one(report.Warn, name, "cannot read "+codex+"/"+CodexFiles()[i]+": "+file.Problem)...)
		} else if routesCodex(file) {
			switch CodexFiles()[i] {
			case "hooks.json":
				codexHooks = true
			case "config.toml":
				codexConfig = true
			}
		}
	}
	var where, fixes, synced []string
	for _, home := range claude {
		if !home.routesClaude() {
			continue
		}
		where = append(where, "~/"+home.folder)
		synced = append(synced, home.folder)
		if home.folder == ".claude" {
			fixes = append(fixes, "headroom unwrap claude")
		} else {
			fixes = append(fixes, "remove only Headroom's headroom-init-claude hooks and proxy URL (env.ANTHROPIC_BASE_URL) from ~/"+
				home.folder+"/settings.json and its proxy URL from ~/"+home.folder+
				"/settings.sync-local.json if present (headroom unwrap claude reaches ~/.claude only)")
		}
	}
	if codexHooks || codexConfig {
		where = append(where, codex)
		if codex == "~/.codex" {
			synced = append(synced, ".codex")
		}
	}
	if codexConfig {
		fixes = append(fixes, "headroom unwrap codex")
	}
	if codexHooks {
		fixes = append(fixes, "take the hook whose command holds headroom-init-codex out of "+codex+"/hooks.json"+
			" (headroom unwrap codex reaches config.toml only)")
	}
	switch {
	case where != nil:
		advice := strings.Join(fixes, " and ")
		if len(synced) > 0 {
			advice += ", then " + syncFor(synced...)
		}
		return append(findings, one(report.Warn, name, "headroom init/wrap routes "+strings.Join(where, ", ")+
			" through a local proxy, so plain claude/codex fail while it is down (and Claude loses Remote Control): "+
			advice)...)
	case findings != nil:
		return findings
	}
	return one(report.OK, name, "only j-cc and its Codex workers use it")
}

// PiExtensions are the extensions dotfiles gives Pi.
func PiExtensions() []string { return []string{"jev-sonnet-fallback.ts", "rtk.ts"} }

func (f Facts) piExtensions() []machine.Finding {
	const name = "pi-extensions"
	absent := slices.DeleteFunc(PiExtensions(), func(file string) bool { return slices.Contains(f.PiExtensions, file) })
	if len(absent) > 0 {
		return one(report.Warn, name, "missing "+strings.Join(absent, ", ")+": just pi-extensions-install")
	}
	return one(report.OK, name, strings.Join(PiExtensions(), ", "))
}
