package piagent_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
)

func TestParseCommand(t *testing.T) {
	const home = "/home/pi/git/egm"
	for _, c := range []struct {
		name  string
		argv  []string
		want  piagent.Command
		usage bool
	}{
		{name: "no word at all", argv: nil, usage: true},
		{name: "an unknown word", argv: []string{"bootstrap"}, usage: true},
		{
			name: "install", argv: []string{"install"},
			want: piagent.Command{Name: "install"},
		},
		{
			name: "install --egm-only", argv: []string{"install", "--egm-only"},
			want: piagent.Command{Name: "install", EGMOnly: true},
		},
		{name: "install with another flag", argv: []string{"install", "--all"}, usage: true},
		{
			name: "verify-egm takes the home's bundle", argv: []string{"verify-egm"},
			want: piagent.Command{Name: "verify-egm", Root: home},
		},
		{
			name: "verify-egm takes the named directory", argv: []string{"verify-egm", "/tmp/egm"},
			want: piagent.Command{Name: "verify-egm", Root: "/tmp/egm"},
		},
		{name: "verify-egm takes one directory", argv: []string{"verify-egm", "a", "b"}, usage: true},
		{
			name: "egm-release --json", argv: []string{"egm-release", "--json"},
			want: piagent.Command{Name: "egm-release"},
		},
		{name: "egm-release without --json", argv: []string{"egm-release"}, usage: true},
		{name: "egm-release with another flag", argv: []string{"egm-release", "--yaml"}, usage: true},
		{
			name: "egm-required-paths", argv: []string{"egm-required-paths"},
			want: piagent.Command{Name: "egm-required-paths"},
		},
		{
			name: "refresh-rtk", argv: []string{"refresh-rtk"},
			want: piagent.Command{Name: "refresh-rtk"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, err := piagent.ParseCommand(c.argv, home)
			if c.usage {
				if !errors.Is(err, piagent.ErrUsage) {
					t.Fatalf("ParseCommand(%q) = %+v, %v; want the usage error", c.argv, got, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseCommand(%q): %v", c.argv, err)
			}
			if got != c.want {
				t.Errorf("ParseCommand(%q) = %+v, want %+v", c.argv, got, c.want)
			}
		})
	}
}

func TestParseCommandUsageCarriesTheUsageLine(t *testing.T) {
	if piagent.ErrUsage.Error() != piagent.Usage {
		t.Errorf("the usage error says %q", piagent.ErrUsage.Error())
	}
}

// manifest is a package manifest that declares these sources.
func manifest(sources ...string) []byte {
	quoted := make([]string, 0, len(sources))
	for _, source := range sources {
		quoted = append(quoted, `"`+source+`"`)
	}
	return []byte("[" + strings.Join(quoted, ",") + "]")
}

func TestOnlyAFullInstallRetiresPiGoalX(t *testing.T) {
	const tag = "v0.2.0"
	egm := piagent.EGMPackage + "@" + tag
	all := manifest("npm:pi-web-access", piagent.EGMSource)
	kept := []string{egm, "npm:pi-web-access", "npm:pi-goal-x-extra"}
	for _, tc := range []struct {
		name       string
		configured []string
		egmOnly    bool
		want       [][]string
	}{
		{"new home", nil, false, [][]string{{"install", "npm:pi-web-access"}, {"install", egm}}},
		{"bare", append(slices.Clone(kept), "npm:pi-goal-x"), false, [][]string{{"remove", "npm:pi-goal-x"}}},
		{"pinned", append(slices.Clone(kept), "npm:pi-goal-x@1.2.3"), false, [][]string{{"remove", "npm:pi-goal-x"}}},
		{"second run", kept, false, nil},
		{"EGM alone", append(slices.Clone(kept), "npm:pi-goal-x"), true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := piagent.PlanInstall(all, tag, tc.configured, tc.egmOnly)
			if err != nil {
				t.Fatal(err)
			}
			if got := piagent.InstallSteps(plan, true); !slices.EqualFunc(got, tc.want, slices.Equal[[]string]) {
				t.Errorf("Pi calls = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestPlanInstall(t *testing.T) {
	const tag = "v0.2.0"
	egm := piagent.EGMPackage + "@" + tag
	all := manifest("npm:pi-web-access@0.37.0", piagent.EGMSource)
	configured := []string{"npm:pi-web-access@0.36.0", piagent.EGMPackage + "@v0.1.0", "npm:pi-memory"}

	t.Run("a full run installs every declared source", func(t *testing.T) {
		plan, err := piagent.PlanInstall(all, tag, configured, false)
		if err != nil {
			t.Fatalf("PlanInstall: %v", err)
		}
		if plan.EGMSource != egm {
			t.Errorf("the EGM source is %q", plan.EGMSource)
		}
		if !slices.Equal(plan.Sources, []string{"npm:pi-web-access@0.37.0", egm}) {
			t.Errorf("the sources are %v", plan.Sources)
		}
		if !plan.WantEGM {
			t.Error("EGM is declared but the plan does not want it")
		}
		if !slices.Equal(plan.OldEGM, []string{piagent.EGMPackage + "@v0.1.0"}) {
			t.Errorf("the old EGM pins are %v", plan.OldEGM)
		}
		if !slices.Equal(plan.Retired, []string{"npm:pi-memory"}) {
			t.Errorf("the retired packages are %v", plan.Retired)
		}
		if !slices.Equal(plan.NpmDirs, []string{"pi-web-access"}) {
			t.Errorf("the npm directories are %v", plan.NpmDirs)
		}
	})

	t.Run("an EGM-only run installs EGM alone and retires nothing", func(t *testing.T) {
		plan, err := piagent.PlanInstall(all, tag, configured, true)
		if err != nil {
			t.Fatalf("PlanInstall: %v", err)
		}
		if !slices.Equal(plan.Sources, []string{egm}) {
			t.Errorf("the sources are %v", plan.Sources)
		}
		if plan.Retired != nil {
			t.Errorf("an EGM-only run retires %v", plan.Retired)
		}
		if plan.NpmDirs != nil {
			t.Errorf("an EGM-only run wants the npm directories %v", plan.NpmDirs)
		}
	})

	t.Run("an EGM-only run is refused when EGM is not declared", func(t *testing.T) {
		if _, err := piagent.PlanInstall(manifest("npm:other"), tag, nil, true); err == nil {
			t.Error("an undeclared EGM was accepted")
		}
	})

	t.Run("a full run without EGM is a plan that does not want it", func(t *testing.T) {
		plan, err := piagent.PlanInstall(manifest("npm:other"), tag, nil, false)
		if err != nil {
			t.Fatalf("PlanInstall: %v", err)
		}
		if plan.WantEGM {
			t.Error("EGM is not declared but the plan wants it")
		}
	})

	t.Run("a manifest that is not a list of sources is refused", func(t *testing.T) {
		if _, err := piagent.PlanInstall([]byte("{}"), tag, nil, false); err == nil {
			t.Error("a manifest that is not a list was accepted")
		}
	})
}

func TestNpmDirs(t *testing.T) {
	got := piagent.NpmDirs([]string{"npm:@scope/name@1.2.3", "git:github.com/a/b@v1", "npm:plain"})
	if !slices.Equal(got, []string{"@scope/name", "plain"}) {
		t.Errorf("NpmDirs = %v", got)
	}
	if got := piagent.NpmDirs(nil); got != nil {
		t.Errorf("NpmDirs(nil) = %v", got)
	}
}

func TestInstallSteps(t *testing.T) {
	const tag = "v0.2.0"
	egm := piagent.EGMPackage + "@" + tag
	old := piagent.EGMPackage + "@v0.1.0"

	t.Run("a retired declaration is removed first", func(t *testing.T) {
		plan := piagent.InstallPlan{
			Sources: []string{"npm:keep"}, Configured: []string{"npm:keep", "npm:pi-memory"},
			Retired: []string{"npm:pi-memory"},
		}
		want := [][]string{{"remove", "npm:pi-memory"}}
		if got := piagent.InstallSteps(plan, false); !equalSteps(got, want) {
			t.Errorf("InstallSteps = %v, want %v", got, want)
		}
	})

	t.Run("a source already configured is left alone", func(t *testing.T) {
		plan := piagent.InstallPlan{Sources: []string{"npm:keep"}, Configured: []string{"npm:keep"}}
		if got := piagent.InstallSteps(plan, false); len(got) != 0 {
			t.Errorf("a configured source asks for %v", got)
		}
	})

	t.Run("a moved pin is removed before the new one is installed", func(t *testing.T) {
		plan := piagent.InstallPlan{
			Sources:    []string{"npm:web@0.37.0"},
			Configured: []string{"npm:web@0.36.0"},
		}
		want := [][]string{{"remove", "npm:web@0.36.0"}, {"install", "npm:web@0.37.0"}}
		if got := piagent.InstallSteps(plan, false); !equalSteps(got, want) {
			t.Errorf("InstallSteps = %v, want %v", got, want)
		}
	})

	t.Run("a configured EGM whose bundle is gone is installed again", func(t *testing.T) {
		plan := piagent.InstallPlan{
			EGMSource: egm, WantEGM: true,
			Sources: []string{egm}, Configured: []string{egm},
		}
		if got := piagent.InstallSteps(plan, true); len(got) != 0 {
			t.Errorf("a bundle that is in place asks for %v", got)
		}
		want := [][]string{{"install", egm}}
		if got := piagent.InstallSteps(plan, false); !equalSteps(got, want) {
			t.Errorf("InstallSteps = %v, want %v", got, want)
		}
	})

	t.Run("an EGM pin that moved removes the old tag", func(t *testing.T) {
		plan := piagent.InstallPlan{
			EGMSource: egm, WantEGM: true, OldEGM: []string{old},
			Sources: []string{egm}, Configured: []string{old},
		}
		want := [][]string{{"remove", old}, {"install", egm}}
		if got := piagent.InstallSteps(plan, false); !equalSteps(got, want) {
			t.Errorf("InstallSteps = %v, want %v", got, want)
		}
	})
}

func equalSteps(got, want [][]string) bool {
	if len(got) != len(want) {
		return false
	}
	for i := range got {
		if !slices.Equal(got[i], want[i]) {
			return false
		}
	}
	return true
}

func TestGuardBundle(t *testing.T) {
	old := []string{piagent.EGMPackage + "@v0.1.0"}
	for _, c := range []struct {
		name    string
		plan    piagent.InstallPlan
		present bool
		want    piagent.BundleGuard
	}{
		{
			name: "no EGM in the plan", plan: piagent.InstallPlan{}, present: true,
			want: piagent.GuardNone,
		},
		{
			name: "no bundle in the home", plan: piagent.InstallPlan{WantEGM: true},
			want: piagent.GuardNone,
		},
		{
			name: "the pin stands", plan: piagent.InstallPlan{WantEGM: true}, present: true,
			want: piagent.GuardVerify,
		},
		{
			name: "the pin moved", plan: piagent.InstallPlan{WantEGM: true, OldEGM: old}, present: true,
			want: piagent.GuardClean,
		},
		{
			name: "the pin moved but no bundle is there",
			plan: piagent.InstallPlan{WantEGM: true, OldEGM: old}, want: piagent.GuardNone,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := piagent.GuardBundle(c.plan, c.present); got != c.want {
				t.Errorf("GuardBundle = %q, want %q", got, c.want)
			}
		})
	}
}

func TestUnsafeIndex(t *testing.T) {
	for _, c := range []struct {
		name  string
		flags string
		want  bool
	}{
		{name: "an empty index", flags: ""},
		{name: "only cached entries", flags: "H docs/a.md\x00H LICENSE\x00"},
		{name: "a skip-worktree entry", flags: "H docs/a.md\x00S LICENSE\x00", want: true},
		{name: "an assume-unchanged entry", flags: "h LICENSE\x00", want: true},
		{name: "a sparse directory", flags: "S docs\x00", want: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := piagent.UnsafeIndex(c.flags); got != c.want {
				t.Errorf("UnsafeIndex(%q) = %v, want %v", c.flags, got, c.want)
			}
		})
	}
}

func TestOwnGuide(t *testing.T) {
	for _, c := range []struct {
		name   string
		placed piagent.Placed
		want   bool
	}{
		{name: "nothing is there", want: true},
		{
			name: "our own guide", want: true,
			placed: piagent.Placed{File: true, Text: piagent.EGMGuideMarker + "body"},
		},
		{
			// The Python installer wrote the guide with Windows line ends.
			name: "our own guide, written with CRLF", want: true,
			placed: piagent.Placed{File: true, Text: "<!-- dotfiles-managed: egm-guide -->\r\nbody\r\n"},
		},
		{
			name:   "our marker with more on its line",
			placed: piagent.Placed{File: true, Text: "<!-- dotfiles-managed: egm-guide -->mine\r\n"},
		},
		{
			name:   "our marker, then a lone carriage return",
			placed: piagent.Placed{File: true, Text: "<!-- dotfiles-managed: egm-guide -->\rmine\n"},
		},
		{
			name:   "a file of the person's",
			placed: piagent.Placed{File: true, Text: "my own notes"},
		},
		{
			name:   "a file of the person's that opens with an empty line",
			placed: piagent.Placed{File: true, Text: "\r\nmy own notes"},
		},
		{name: "a symlink", placed: piagent.Placed{Link: true}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := piagent.OwnGuide(c.placed); got != c.want {
				t.Errorf("OwnGuide(%+v) = %v, want %v", c.placed, got, c.want)
			}
		})
	}
}

func TestContextNamesFollowPisPrecedence(t *testing.T) {
	want := []string{"AGENTS.override.md", "AGENTS.md", "AGENTS.MD", "CLAUDE.md", "CLAUDE.MD"}
	if got := piagent.ContextNames(); !slices.Equal(got, want) {
		t.Errorf("ContextNames = %v, want %v", got, want)
	}
}

func TestOwnExtensions(t *testing.T) {
	got := piagent.OwnExtensions([]string{"a.ts", "README.md", "b.ts", "c.tsx"})
	if !slices.Equal(got, []string{"a.ts", "b.ts"}) {
		t.Errorf("OwnExtensions = %v", got)
	}
	if got := piagent.OwnExtensions(nil); len(got) != 0 {
		t.Errorf("OwnExtensions(nil) = %v", got)
	}
}

func TestRetireCandidates(t *testing.T) {
	got := piagent.RetireCandidates([]string{"a.ts", "gone.ts", "notes.md"}, []string{"a.ts"})
	if !slices.Equal(got, []string{"gone.ts"}) {
		t.Errorf("RetireCandidates = %v", got)
	}
	if got := piagent.RetireCandidates([]string{"a.ts"}, []string{"a.ts"}); got != nil {
		t.Errorf("a shipped extension is a candidate: %v", got)
	}
}

func TestAgentsToRender(t *testing.T) {
	names := []string{"egm-reviewer.md", "worker.md", "notes.txt"}
	if got := piagent.AgentsToRender(names, false); !slices.Equal(got, []string{"egm-reviewer.md", "worker.md"}) {
		t.Errorf("a full run renders %v", got)
	}
	if got := piagent.AgentsToRender(names, true); !slices.Equal(got, []string{"egm-reviewer.md"}) {
		t.Errorf("an EGM-only run renders %v", got)
	}
}

func TestOwnAgent(t *testing.T) {
	const marker = piagent.AgentMarker
	for _, c := range []struct {
		name   string
		placed piagent.Placed
		want   bool
	}{
		{name: "nothing is there", want: true},
		{
			name: "a file we wrote", want: true,
			placed: piagent.Placed{File: true, Text: "body\n\n" + marker + "\n"},
		},
		{name: "a file of the person's", placed: piagent.Placed{File: true, Text: "my agent"}},
		{name: "a symlink of someone else's", placed: piagent.Placed{Link: true}},
		{
			name: "a symlink to a file of ours", want: true,
			placed: piagent.Placed{Link: true, Text: marker},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := piagent.OwnAgent(c.placed, marker); got != c.want {
				t.Errorf("OwnAgent(%+v) = %v, want %v", c.placed, got, c.want)
			}
		})
	}
}

func TestSymlinks(t *testing.T) {
	for platform, want := range map[string]bool{
		"windows": false, "linux": true, "darwin": true,
	} {
		if got := piagent.Symlinks(platform); got != want {
			t.Errorf("Symlinks(%q) = %v, want %v", platform, got, want)
		}
	}
}

func TestRefusedKind(t *testing.T) {
	if got := piagent.RefusedKind(piagent.Placed{Link: true}); got != "unrelated extension symlink" {
		t.Errorf("a symlink is refused as %q", got)
	}
	if got := piagent.RefusedKind(piagent.Placed{File: true}); got != "user extension" {
		t.Errorf("a file is refused as %q", got)
	}
}

func TestRtkVersion(t *testing.T) {
	if got := piagent.RtkVersion(0, "rtk 1.22.3 (linux)"); got != "1.22.3" {
		t.Errorf("RtkVersion = %q", got)
	}
	if got := piagent.RtkVersion(1, "rtk 1.22.3"); got != "" {
		t.Errorf("a failed call gives the version %q", got)
	}
	if got := piagent.RtkVersion(0, "rtk unknown"); got != "" {
		t.Errorf("an answer without a version gives %q", got)
	}
}

func TestReleaseFromSaysWhereTheReleaseCameFrom(t *testing.T) {
	tag, commit, from, err := piagent.ReleaseFrom(nil)
	if err != nil {
		t.Fatalf("ReleaseFrom: %v", err)
	}
	if from != "pinned" || commit != piagent.EGMCommit {
		t.Errorf("an empty environment gives %q from %q", commit, from)
	}
	if _, pinned, _ := strings.Cut(piagent.EGMSource, "@"); tag != pinned {
		t.Errorf("an empty environment gives the tag %q, want %q", tag, pinned)
	}
	environ := map[string]string{
		"DOTFILES_EGM_TAG":    "v9.9.9",
		"DOTFILES_EGM_COMMIT": strings.Repeat("a", 40),
	}
	tag, commit, from, err = piagent.ReleaseFrom(environ)
	if err != nil {
		t.Fatalf("ReleaseFrom: %v", err)
	}
	if tag != "v9.9.9" || commit != strings.Repeat("a", 40) || from != "deploy" {
		t.Errorf("deploy's release is %q %q from %q", tag, commit, from)
	}
	if _, _, _, err := piagent.ReleaseFrom(map[string]string{"DOTFILES_EGM_TAG": "v1.0.0"}); err == nil {
		t.Error("a tag without its commit was accepted")
	}
}
