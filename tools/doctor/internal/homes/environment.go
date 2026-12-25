package homes

import (
	"path"
	"strings"
)

// configDir points Claude Code at a home.
const configDir = "CLAUDE_CONFIG_DIR"

// Rehearsal is the environment for a child when a run is pointed at another
// home: that home, and none of the variables that would lead an agent's tool
// back to the real homes. Windows takes the home from USERPROFILE.
func Rehearsal(environment []string, home string) []string {
	if home == "" {
		return environment
	}
	kept := []string{"HOME=" + home, "USERPROFILE=" + home}
	for _, pair := range environment {
		name, _, _ := strings.Cut(pair, "=")
		if !leadsHome(strings.ToUpper(name)) {
			kept = append(kept, pair)
		}
	}
	return kept
}

func leadsHome(name string) bool {
	for _, prefix := range []string{configDir, "XDG_", "CODEX_HOME", "GEMINI_", "PI_CODING_AGENT_DIR"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return name == "HOME" || name == "USERPROFILE"
}

// Value reads one variable. An empty one counts as unset, as the agents have
// it.
func Value(environment []string, name string) string {
	for _, pair := range environment {
		if found, value, _ := strings.Cut(pair, "="); found == name {
			return value
		}
	}
	return ""
}

// Readable is the environment of a run in which Value finds a name as the
// system does. Windows does not tell the case of a name apart, so there every
// name gets capitals. A child gets the environment as it was.
func Readable(system string, environment []string) []string {
	if system != "windows" {
		return environment
	}
	readable := make([]string, 0, len(environment))
	for _, pair := range environment {
		name, value, _ := strings.Cut(pair, "=")
		readable = append(readable, strings.ToUpper(name)+"="+value)
	}
	return readable
}

// CodexHome is the home of Codex.
func CodexHome(environment []string, user string) string {
	if set := Value(environment, "CODEX_HOME"); set != "" {
		return set
	}
	return path.Join(user, ".codex")
}

// PiAgent is the folder where Pi keeps what belongs to one user.
func PiAgent(environment []string, user string) string {
	if set := Value(environment, "PI_CODING_AGENT_DIR"); set != "" {
		return set
	}
	return path.Join(user, ".pi/agent")
}

// PlainClaude is the environment of a `claude` that belongs to no home,
// whatever home started this run: it keeps its registry in the user's home.
func PlainClaude(environment []string) []string {
	var kept []string
	for _, pair := range environment {
		if name, _, _ := strings.Cut(pair, "="); !strings.EqualFold(name, configDir) {
			kept = append(kept, pair)
		}
	}
	return kept
}

// ClaudeAt is the environment of the `claude` of one home.
func ClaudeAt(environment []string, home string) []string {
	return append(PlainClaude(environment), configDir+"="+home)
}
