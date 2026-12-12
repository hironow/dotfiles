package rules

import (
	"strings"
	"testing"
)

func TestTrackedRTKSettings(t *testing.T) {
	const marker = "RTK_HOOK_PERMISSION_DECISION"
	for _, source := range []string{".claude/settings.shared.json", ".claude/settings.shared.macos.json", ".claude/settings.profiles/work-d.json", ".claude/settings.hooks.json", ".claude/settings.future/nested/raw.json"} {
		for _, tc := range []struct {
			name  string
			value any
			valid bool
		}{
			{"clean", "{}", true},
			{"outside-env", `{"note":"before ` + marker + ` after"}`, false},
			{"invalid-utf8", string([]byte{0xff}), false},
			{"absent", nil, false},
		} {
			t.Run(source+"/"+tc.name, func(t *testing.T) {
				files := map[string]any{"other.json": marker, ".claude/settings.untracked.json": marker}
				if tc.value != nil {
					files[source] = tc.value
				}
				got := trackedRTKSettings().Check(Inputs{jsInventoryPathspec: []string{source, "other.json"}, trackedFiles: files})
				if tc.valid && len(got) != 0 || !tc.valid && (len(got) != 1 || got[0].Path != source) {
					t.Fatalf("unexpected findings: %v", got)
				}
			})
		}
	}
}

func TestRetiredPathInventory(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range newRetiredPrefixes() {
		if p == "" || strings.TrimSpace(p) != p || strings.HasPrefix(p, "/") || seen[p] {
			t.Fatalf("bad retired prefix %q", p)
		}
		seen[p] = true
	}
	for _, tc := range []struct {
		path string
		bad  bool
	}{
		{"docs/plan/other.md", false},
		{"tofu/tailnet/main.tf", false},
		{"exes/file", false},
		{"tofu/exe/main.tf", true},
		{"exe/docs/new", true},
		{"docs/plan/exe-google-ax.md.old", true},
	} {
		got := retiredStackInventory().Check(Inputs{jsInventoryPathspec: []string{tc.path}})
		if (len(got) != 0) != tc.bad {
			t.Errorf("%q: %v", tc.path, got)
		}
	}
}

func TestIndexedSymlinkPolicy(t *testing.T) {
	r := noIndexedSymlinks()
	for _, links := range [][]string{nil, {"CLAUDE.md", "nested/space and\nnewline"}} {
		if got := r.Check(Inputs{symlinkGlob: links}); len(got) != len(links) || len(got) > 1 && !strings.Contains(got[1].Message, `\n`) {
			t.Fatalf("links %q: %v", links, got)
		}
	}
}
