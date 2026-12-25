package logsink_test

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/logsink"
)

func TestBaseUsesOnlyAbsoluteEnvironmentPaths(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"XDG absolute", map[string]string{"XDG_STATE_HOME": "/state", "HOME": "/home/test"}, "/state"},
		{"XDG relative", map[string]string{"XDG_STATE_HOME": "state", "HOME": "/home/test"}, filepath.FromSlash("/home/test/.local/state")},
		{"HOME fallback", map[string]string{"HOME": "/home/test"}, filepath.FromSlash("/home/test/.local/state")},
		{"nothing", nil, ""},
		{"relative HOME", map[string]string{"HOME": "home/test"}, ""},
		{"relative XDG only", map[string]string{"XDG_STATE_HOME": "state"}, ""},
	}
	if runtime.GOOS == "windows" {
		cases = []struct {
			name string
			env  map[string]string
			want string
		}{
			{"XDG absolute", map[string]string{"XDG_STATE_HOME": `C:\state`, "USERPROFILE": `C:\Users\test`}, `C:\state`},
			{"XDG relative", map[string]string{"XDG_STATE_HOME": `state`, "USERPROFILE": `C:\Users\test`}, `C:\Users\test\.local\state`},
			{"XDG drive relative", map[string]string{"XDG_STATE_HOME": `C:state`, "USERPROFILE": `C:\Users\test`}, `C:\Users\test\.local\state`},
			{"profile fallback", map[string]string{"USERPROFILE": `C:\Users\test`}, `C:\Users\test\.local\state`},
			{"never app data", map[string]string{"LOCALAPPDATA": `C:\Users\test\AppData\Local`}, ""},
			{"relative profile", map[string]string{"USERPROFILE": `Users\test`}, ""},
		}
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := logsink.Base(func(key string) (string, bool) { value, exists := c.env[key]; return value, exists })
			if got != c.want || ok != (c.want != "") {
				t.Fatalf("Base = %q, %v; want %q, %v", got, ok, c.want, c.want != "")
			}
		})
	}
}

// The message of a run that finds no base names every variable that Base
// reads on this system, and no other.
func TestBaseVariablesAreTheOnesBaseReads(t *testing.T) {
	var read []string
	logsink.Base(func(key string) (string, bool) { read = append(read, key); return "", false })
	if got, want := logsink.BaseVariables(), strings.Join(read, " or "); got != want {
		t.Errorf("BaseVariables = %q, but Base reads %q", got, want)
	}
}
