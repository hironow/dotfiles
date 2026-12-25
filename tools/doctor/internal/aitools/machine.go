package aitools

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
)

// MiseConfig is the global config of mise: it says which tools this machine
// has and what every shell gets as its environment.
type MiseConfig struct {
	// Place is where mise reads it, and Live what it says there.
	Place string
	Live  Text
	// Folder and File are where the folder and the file really are, after
	// every link on the way.
	Folder, File string
	// Tracked is the answer of git for the copy of origin/main.
	Tracked machine.Answer
	// Checkout is the copy of this checkout.
	Checkout Text
}

// MisePlace is where mise reads its global config.
func MisePlace(environment []string, home string) string {
	folder := homes.Value(environment, "MISE_CONFIG_DIR")
	if folder == "" {
		config := homes.Value(environment, "XDG_CONFIG_HOME")
		if config == "" {
			config = path.Join(home, ".config")
		}
		folder = path.Join(config, "mise")
	}
	return path.Join(folder, "config.toml")
}

// MiseConfigSource is the file of a checkout that `just deploy` places, and
// TrackedMiseConfig that of origin/main.
const (
	MiseConfigSource  = "config/mise/config.toml"
	TrackedMiseConfig = "origin/main:" + MiseConfigSource
)

// symlinkedInto is the file that the config is only a link to.
func (m MiseConfig) symlinkedInto() string {
	name := m.Place[strings.LastIndexAny(m.Place, `/\`)+1:]
	if m.File == "" || slices.Contains([]string{m.Folder + "/" + name, m.Folder + `\` + name}, m.File) {
		return ""
	}
	return m.File
}

// findings compares the live config with that of origin/main. A copy that
// differs changes the tools of the whole machine without a word: a checkout
// at an old commit once switched rtk and headroom off for 40 minutes, through
// a symlink that leads into it.
func (m MiseConfig) findings() []machine.Finding {
	const name = "mise-config"
	switch {
	case m.Live.Problem != "":
		return one(report.Warn, name, "cannot read "+m.Place+": "+m.Live.Problem)
	case m.Live.Body == nil:
		return one(report.Warn, name, "no "+m.Place+": no tool or [env] of this repo is active -- run: just deploy")
	case !m.Tracked.Worked():
		return m.againstTheCheckout(name)
	case withoutPlatform(string(m.Live.Body)) == withoutPlatform(m.Tracked.Stdout):
		return one(report.OK, name, m.Place+" matches origin/main")
	}
	if target := m.symlinkedInto(); target != "" {
		return one(report.Warn, name, m.Place+" differs from origin/main's and is a symlink to "+target+
			", so this machine's tools and [env] are whatever that checkout holds -- put it back on main "+
			"(`just deploy` copies the file onto itself through the symlink and cannot fix it)")
	}
	return one(report.Warn, name, m.Place+" differs from origin/main's: the deployed copy is stale or edited by hand -- run: just deploy")
}

// againstTheCheckout compares the live config with what `just deploy` would
// place, where git cannot show that of origin/main.
func (m MiseConfig) againstTheCheckout(name string) []machine.Finding {
	const why = " (origin/main's copy is unreadable: no git, or no fetch yet)"
	switch {
	case m.Checkout.Body == nil:
		return one(report.OK, name, m.Place+" present, not compared"+why)
	case withoutPlatform(string(m.Live.Body)) == withoutPlatform(string(m.Checkout.Body)):
		return one(report.OK, name, m.Place+" matches this checkout's"+why)
	}
	return one(report.Warn, name, m.Place+" differs from this checkout's"+why+" -- run: just deploy")
}

// withoutPlatform is a text without its platform: a checkout can have the line
// ends of Windows, and git prints those of the repository.
func withoutPlatform(text string) string {
	return strings.TrimSpace(strings.ReplaceAll(text, "\r\n", "\n"))
}

// SkillsStore is the committed declaration of the skills, and the folders
// that the store of this machine holds.
type SkillsStore struct {
	Declaration Text
	Held        []string
}

// findings: a pull that adds skills to the declaration leaves the store of
// every other machine behind (ADR 0038).
func (s SkillsStore) findings() []machine.Finding {
	const name = "skills-store"
	const shown = 3
	declared, err := skills.ParseDeclaration(s.Declaration.Body)
	if err != nil {
		return one(report.Warn, name, "cannot read "+skills.Declaration+": missing, or not the expected shape")
	}
	var missing []string
	for _, record := range declared {
		if !slices.Contains(s.Held, record.InstalledDir) {
			missing = append(missing, record.InstalledDir)
		}
	}
	if len(missing) == 0 {
		return one(report.OK, name, fmt.Sprintf("%d declared skill(s) in the store", len(declared)))
	}
	slices.Sort(missing)
	named := strings.Join(missing[:min(shown, len(missing))], ", ")
	if len(missing) > shown {
		named += fmt.Sprintf(", +%d more", len(missing)-shown)
	}
	return one(report.Warn, name, fmt.Sprintf("%d of %d declared skill(s) missing from the store (%s): run: just restore-skills-lock",
		len(missing), len(declared), named))
}
