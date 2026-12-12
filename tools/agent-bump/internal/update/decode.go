package update

import (
	"fmt"

	json "github.com/goccy/go-json/v2"
	"github.com/hironow/dotfiles/tools/agent-bump/internal/bump"
)

func decodeDeclarations(files map[string]string) (bump.Declarations, error) {
	var claude bump.Marketplaces
	if err := json.Unmarshal([]byte(files[bump.ClaudePlugins]), &claude); err != nil {
		return bump.Declarations{}, fmt.Errorf("%s: %w", bump.ClaudePlugins, err)
	}
	var pi []string
	if err := json.Unmarshal([]byte(files[bump.PiPackages]), &pi); err != nil {
		return bump.Declarations{}, fmt.Errorf("%s: %w", bump.PiPackages, err)
	}
	var skills bump.Skills
	if err := json.Unmarshal([]byte(files[bump.SkillLock]), &skills); err != nil {
		return bump.Declarations{}, fmt.Errorf("%s: %w", bump.SkillLock, err)
	}
	return bump.DeclaredItems(claude, pi, skills, files[bump.PiInstaller])
}
