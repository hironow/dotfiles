package homes

import "strings"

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
	for _, prefix := range []string{"CLAUDE_CONFIG_DIR", "XDG_", "CODEX_HOME", "GEMINI_"} {
		if strings.HasPrefix(name, prefix) {
			return true
		}
	}
	return name == "HOME" || name == "USERPROFILE"
}
