package homes_test

import (
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
)

func wantList(t *testing.T, what string, got, want []string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s = %q, want %q", what, got, want)
	}
}

func TestARehearsalLeadsNoChildToTheRealHomes(t *testing.T) {
	real := []string{"HOME=/real", "UserProfile=C:/real", "CLAUDE_CONFIG_DIR=/real/.claude", "XDG_CONFIG_HOME=/real/.config", "CODEX_HOME=/real/.codex", "GEMINI_HOME=/real/.gemini", "PATH=/bin", "HOMEBREW=1"}
	wantList(t, "a rehearsal", homes.Rehearsal(real, "/tmp/home"), []string{"HOME=/tmp/home", "USERPROFILE=/tmp/home", "PATH=/bin", "HOMEBREW=1"})
	wantList(t, "a real run", homes.Rehearsal(real, ""), real)
}
