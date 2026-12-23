package load

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/repo-lint/internal/rules"
)

func TestWorkflowUsesReadsScalarsAndComments(t *testing.T) {
	yq, err := exec.LookPath("yq")
	if err != nil {
		t.Skip("requires mikefarah/yq")
	}
	root := t.TempDir()
	const path = ".github/workflows/fixture.yaml"
	const glob = ".github/workflows/*.yaml"
	sha := strings.Repeat("a", 40)
	for _, tc := range []struct {
		name, job string
		bad       bool
	}{
		{"quoted remote", "steps:\n      - uses: 'owner/action@" + sha + "' # v1.2.3", false},
		{"pinned flow", "steps:\n      - {uses: 'owner/action@" + sha + "'} # v1.2.3", false},
		{"floating flow", "steps: [{uses: 'owner/action@main'}]", true},
		{"version prefix only", "uses: owner/repo/.github/workflows/test.yaml@" + sha + " # v1junk", true},
		{"quoted local", "steps: [{uses: './.github/actions/test'}]", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			write(t, root, path, "jobs:\n  test:\n    "+tc.job+"\n")
			value, err := (Files{Root: root, YQ: yq}).Load(rules.Input{Path: path, Format: rules.WorkflowUses})
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range rules.All(runtime.GOOS, time.Time{}) {
				if r.ID == "workflow-action-pinned-to-a-full-sha" {
					findings := r.Check(rules.Inputs{glob: map[string]any{path: value}})
					if (len(findings) > 0) != tc.bad {
						t.Fatalf("value %v, findings %v", value, findings)
					}
					return
				}
			}
			t.Fatal("rule not registered")
		})
	}
}
