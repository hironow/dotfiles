package launch_test

import (
	"slices"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
)

func TestReadCodexRun(t *testing.T) {
	for name, c := range map[string]struct {
		code            int
		stderr, message string
		want            launch.CodexAnswer
	}{
		"it answered": {0, "a warning\n", " done \n", launch.CodexAnswer{Out: "done"}},
		"it hit a limit": {1, "usage limit reached\n", "half an answer", launch.CodexAnswer{
			Code: 1, Err: []string{"usage limit reached", "codex exec ended with exit code 1"},
		}},
		"it failed without a word": {137, "", "", launch.CodexAnswer{
			Code: 137, Err: []string{"codex exec ended with exit code 137"},
		}},
		"it wrote nothing": {0, " ", " \n", launch.CodexAnswer{
			Code: 1, Err: []string{"codex exec wrote no final message"},
		}},
		"it wrote nothing and said why": {0, "stream closed", "", launch.CodexAnswer{
			Code: 1, Err: []string{"stream closed", "codex exec wrote no final message"},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			got := launch.ReadCodexRun(c.code, c.stderr, c.message)
			if got.Out != c.want.Out || got.Code != c.want.Code || !slices.Equal(got.Err, c.want.Err) {
				t.Errorf("ReadCodexRun = %+v, want %+v", got, c.want)
			}
		})
	}
}
