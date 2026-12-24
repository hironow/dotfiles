package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
)

// designDoc is a file the bundle carries and verify-egm does not require: a
// skill reads it at run time, so hiding a change to it must still be refused.
const designDoc = "skills/egm-draft/references/design_doc.md"

// bundle is a real git checkout that holds everything an EGM bundle must hold,
// with the world set to expect its commit.
func bundle(t *testing.T) (*machine, string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("needs git")
	}
	root := t.TempDir()
	for _, name := range append(piagent.RequiredPaths(), designDoc) {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("fixture\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	git(t, root, "init", "--quiet")
	git(t, root, "add", ".")
	git(t, root, "-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid",
		"-c", "commit.gpgsign=false", "commit", "--quiet", "-m", "fixture")
	head := git(t, root, "rev-parse", "HEAD")

	m := newMachine()
	m.World.Files = files{}
	m.World.Host = host{}
	m.World.Platform = runtime.GOOS
	// The release this run must see is the fixture's own commit.
	m.Environ = map[string]string{
		"DOTFILES_EGM_TAG": "v0.2.0", "DOTFILES_EGM_COMMIT": head,
		"PATH": os.Getenv("PATH"), "SYSTEMROOT": os.Getenv("SYSTEMROOT"),
	}
	m.World.Environ = m.Environ
	return m, root
}

func git(t *testing.T, root string, args ...string) string {
	t.Helper()
	command := exec.Command("git", append([]string{"-C", root}, args...)...)
	out, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestACompleteCleanPinnedBundleIsAccepted(t *testing.T) {
	m, root := bundle(t)
	if err := m.verifyEGM(root); err != nil {
		t.Fatalf("verify = %v, want accepted", err)
	}
}

func TestIndexFlagsCannotHideAChangedOrMissingFile(t *testing.T) {
	for _, flag := range []string{"--assume-unchanged", "--skip-worktree"} {
		t.Run(flag, func(t *testing.T) {
			m, root := bundle(t)
			git(t, root, "update-index", flag, designDoc)
			path := filepath.Join(root, filepath.FromSlash(designDoc))
			if flag == "--assume-unchanged" {
				if err := os.WriteFile(path, []byte("hidden modification\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			} else if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
			// Guard the reproduction: git itself reports nothing.
			if status := git(t, root, "status", "--porcelain"); status != "" {
				t.Fatalf("status = %q, want the change hidden", status)
			}
			err := m.verifyEGM(root)
			if err == nil || !strings.Contains(err.Error(), "index state") {
				t.Fatalf("verify = %v, want a refusal about the index state", err)
			}
		})
	}
}

func TestWrongOrExtraBundleContentIsRefusedWithoutCleanup(t *testing.T) {
	for _, damage := range []string{"wrong-ref", "modified", "missing", "untracked", "ignored"} {
		t.Run(damage, func(t *testing.T) {
			m, root := bundle(t)
			target := filepath.Join(root, filepath.FromSlash("skills/egm-draft/SKILL.md"))
			switch damage {
			case "wrong-ref":
				m.Environ["DOTFILES_EGM_COMMIT"] = strings.Repeat("b", 40)
			case "modified":
				if err := os.WriteFile(target, []byte("local edit\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			case "missing":
				if err := os.Remove(target); err != nil {
					t.Fatal(err)
				}
			default:
				target = filepath.Join(root, filepath.FromSlash("skills/extra/SKILL.md"))
				if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(target, []byte("extra skill\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if damage == "ignored" {
					exclude := filepath.Join(root, ".git", "info", "exclude")
					if err := os.WriteFile(exclude, []byte("skills/extra/\n"), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
			head := git(t, root, "rev-parse", "HEAD")
			before, _ := os.ReadFile(target)
			err := m.verifyEGM(root)
			if err == nil {
				t.Fatal("a damaged bundle was accepted")
			}
			for _, want := range []string{"incomplete", "wrong revision", "local changes"} {
				if strings.Contains(err.Error(), want) {
					goto refused
				}
			}
			t.Fatalf("verify = %v, want one of the three refusals", err)
		refused:
			// Nothing is repaired over: the checkout is left as it was.
			if git(t, root, "rev-parse", "HEAD") != head {
				t.Fatal("the checkout was moved")
			}
			now, _ := os.ReadFile(target)
			if string(now) != string(before) {
				t.Fatal("the damaged file was rewritten")
			}
		})
	}
}

func TestABundleWithoutEgmLiteIsIncomplete(t *testing.T) {
	m, root := bundle(t)
	if err := os.Remove(filepath.Join(root, filepath.FromSlash("skills/egm-lite/SKILL.md"))); err != nil {
		t.Fatal(err)
	}
	err := m.verifyEGM(root)
	if err == nil || !strings.Contains(err.Error(), "incomplete") ||
		!strings.Contains(err.Error(), "egm-lite") {
		t.Fatalf("verify = %v, want an incomplete bundle naming egm-lite", err)
	}
}

func TestDeployRequiresTheResolvedCommit(t *testing.T) {
	m, root := bundle(t)
	head := m.Environ["DOTFILES_EGM_COMMIT"]
	m.Environ["DOTFILES_EGM_TAG"] = "v8.9.7"
	m.Environ["DOTFILES_EGM_COMMIT"] = strings.Repeat("a", 40)
	err := m.verifyEGM(root)
	if err == nil || !strings.Contains(err.Error(), "wrong revision") {
		t.Fatalf("verify = %v, want the wrong revision", err)
	}
	// What deploy resolved wins over the pin in the source.
	m.Environ["DOTFILES_EGM_COMMIT"] = head
	if err := m.verifyEGM(root); err != nil {
		t.Fatalf("verify = %v, want accepted", err)
	}
}
