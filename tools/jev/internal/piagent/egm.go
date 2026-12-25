// Package piagent decides what goes into the Pi home: which packages are
// declared, what sits at an extension's destination and what may replace it,
// and whether the EGM bundle is the approved one. Values in, values out.
package piagent

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// The EGM pins. `just agent-bump egm` rewrites these two lines, and every other
// EGM pin, together, so each one stands alone at the start of its line.

// EGMSource is the package and the tag we install.
const EGMSource = "git:github.com/google/elephant-goldfish-model@v0.2.0"

// EGMCommit is the revision that tag must resolve to.
const EGMCommit = "95a088f4348798a1e0053d026d27d9b4b81ec613"

// EGMPackage is the package without its tag.
const EGMPackage = "git:github.com/google/elephant-goldfish-model"

// EGMRelative is where the bundle sits inside the Pi home, in slash form.
const EGMRelative = "git/github.com/google/elephant-goldfish-model"

// The markers that say a file in the Pi home is ours.
const (
	ExtensionMarker = "// dotfiles-managed: "
	AgentMarker     = "<!-- dotfiles-managed: jev-codex-agent -->"
	EGMAgentMarker  = "<!-- dotfiles-managed: egm-reviewer -->"
	EGMGuideMarker  = "<!-- dotfiles-managed: egm-guide -->\n"
	EGMStart        = "<!-- dotfiles-managed: egm:start -->"
	EGMEnd          = "<!-- dotfiles-managed: egm:end -->"
	// VendoredSentinel: a vendored extension keeps the upstream file verbatim
	// below this line.
	VendoredSentinel = "// --- upstream rtk.ts follows, unmodified ---\n"
)

// Skill directories are skills/egm-<name> since v0.1.1 (v0.1.0: egm_<name>);
// the names the agents call did not change.
func egmSkills() []string {
	return []string{
		"bootstrap", "brainstorm", "draft", "drift-report",
		"lite", "resolve", "review", "review-loop",
	}
}

func egmPersonas() []string {
	return []string{
		"bootstrap_orchestrator", "codebase_details", "comprehension", "design_critic",
		"implementation_readiness", "inventive_catalyst", "structural", "style",
		"synthesizer", "zoom_out",
	}
}

func egmStandards() []string {
	return []string{
		"feature-spec", "heilmeier", "implementation-readiness", "re-implementation", "zoom-out",
	}
}

// RequiredPaths are the files an EGM bundle must hold. `just agent-bump egm`
// checks a new tag's tree against this list before it moves any pin.
func RequiredPaths() []string {
	paths := []string{
		"LICENSE",
		"docs/harnesses.md",
		"docs/claude.md",
		"docs/codex.md",
		"resources/execution_instructions.md",
		".claude-plugin/plugin.json",
		".agents/plugins/marketplace.json",
	}
	for _, name := range egmSkills() {
		paths = append(paths, "skills/egm-"+name+"/SKILL.md")
	}
	for _, name := range egmPersonas() {
		paths = append(paths, "agents/"+name+".md")
	}
	for _, name := range egmStandards() {
		paths = append(paths, "resources/document_standards/"+name+"-standard.md")
	}
	return paths
}

// stableTag says whether a tag is a stable vX.Y.Z, and fullCommit whether a
// revision is a full lowercase hash.
func stableTag(tag string) bool {
	return regexp.MustCompile(`^v(0|[1-9][0-9]*)(\.(0|[1-9][0-9]*)){2}$`).MatchString(tag)
}

func fullCommit(commit string) bool {
	return regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(commit)
}

// errRelease says the pair of environment variables is unusable.
var errRelease = errors.New("DOTFILES_EGM_TAG and DOTFILES_EGM_COMMIT require a stable vX.Y.Z tag and its full lowercase commit hash")

// DeployRelease reads the release deploy resolved once for every installer.
// The third result says whether it set one at all.
func DeployRelease(environ map[string]string) (string, string, bool, error) {
	tag, hasTag := environ["DOTFILES_EGM_TAG"]
	commit, hasCommit := environ["DOTFILES_EGM_COMMIT"]
	if !hasTag && !hasCommit {
		return "", "", false, nil
	}
	if !hasTag || !hasCommit || !stableTag(tag) ||
		!fullCommit(commit) || commit == strings.Repeat("0", 40) {
		return "", "", true, errRelease
	}
	return tag, commit, true, nil
}

// Release is the tag and commit to install: deploy's, or the pins above.
func Release(environ map[string]string) (string, string, error) {
	tag, commit, given, err := DeployRelease(environ)
	if err != nil {
		return "", "", err
	}
	if given {
		return tag, commit, nil
	}
	_, pinned, _ := strings.Cut(EGMSource, "@")
	return pinned, EGMCommit, nil
}

// EGMContext replaces only our own block in the Pi context file, leaving the
// person's text byte for byte.
func EGMContext(text, guidePath string) (string, error) {
	block := fmt.Sprintf("%s\nWhen invoking EGM, first read `%s`.\n%s", EGMStart, guidePath, EGMEnd)
	if !strings.Contains(text, EGMStart) && !strings.Contains(text, EGMEnd) {
		if text == "" {
			return block + "\n", nil
		}
		return text + "\n\n" + block + "\n", nil
	}
	if strings.Count(text, EGMStart) != 1 || strings.Count(text, EGMEnd) != 1 {
		return "", errors.New("malformed EGM context markers (not applied)")
	}
	start, end := strings.Index(text, EGMStart), strings.Index(text, EGMEnd)
	if end < start {
		return "", errors.New("malformed EGM context markers (not applied)")
	}
	return text[:start] + block + text[end+len(EGMEnd):], nil
}
