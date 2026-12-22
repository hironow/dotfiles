package host_test

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/skills-doctor/internal/host"
)

func link(t *testing.T, target, name string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, name); err != nil {
		t.Skipf("no symlink here: %v", err)
	}
}

// lock takes every permission from name until the test ends.
func lock(t *testing.T, name string) {
	t.Helper()
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("file modes do not stop this user")
	}
	if err := os.Chmod(name, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(name, 0o755) }) //nolint:gosec // G302: a test folder.
}

func names(m map[string]string) []string { return slices.Sorted(maps.Keys(m)) }

func TestDiskEntersDependenciesOnlyInsideASkill(t *testing.T) {
	root := writeTree(t, map[string]string{
		"/p/node_modules/kit/SKILL.md": "x",
		"/p/skills/a/SKILL.md":         "x",
		"/p/skills/a/node_modules/m/i": "x",
	})
	got, _ := collect(t, host.Disk{Roots: []string{root}}, filepath.ToSlash(root))
	if want := []string{"/p/skills/a/SKILL.md", "/p/skills/a/node_modules/m/i"}; !slices.Equal(names(got), want) {
		t.Errorf("got %v", names(got))
	}
}

func TestDiskReadsALinkedSkillOnce(t *testing.T) {
	root := writeTree(t, map[string]string{
		"/store/a/SKILL.md":  "x",
		"/store/other/x.txt": "not a skill",
		"/agent/skills/.k":   "",
	})
	link(t, filepath.Join(root, "store", "a"), filepath.Join(root, "agent", "skills", "a"))
	link(t, filepath.Join(root, "store", "a"), filepath.Join(root, "agent", "skills", "again"))
	link(t, filepath.Join(root, "store", "other"), filepath.Join(root, "agent", "skills", "other"))
	link(t, filepath.Join(root, "gone"), filepath.Join(root, "agent", "skills", "broken"))

	for _, roots := range [][]string{{filepath.Join(root, "agent")}, {root}, {filepath.Join(root, "agent"), filepath.Join(root, "store")}} {
		got, unread := collect(t, host.Disk{Roots: roots}, filepath.ToSlash(root))
		if want := []string{"/store/a/SKILL.md"}; !slices.Equal(names(got), want) || len(unread) != 0 {
			t.Errorf("roots %v: got %v, unread %v", roots, names(got), unread)
		}
	}
}

func TestDiskReadsAFileLinkedIntoASkill(t *testing.T) {
	root := writeTree(t, map[string]string{"/s/a/SKILL.md": "x", "/elsewhere/run.js": "payload"})
	link(t, filepath.Join(root, "elsewhere", "run.js"), filepath.Join(root, "s", "a", "run.js"))
	got, _ := collect(t, host.Disk{Roots: []string{filepath.Join(root, "s")}}, filepath.ToSlash(root))
	if got["/s/a/run.js"] != "payload" {
		t.Errorf("got %v", got)
	}
}

func TestDiskFollowsALinkedFolderOfSkills(t *testing.T) {
	root := writeTree(t, map[string]string{
		"/agent/settings.json":            "{}",
		"/shared/pack/bad/SKILL.md":       "x",
		"/work/node_modules/kit/SKILL.md": "a dependency",
	})
	link(t, filepath.Join(root, "shared"), filepath.Join(root, "agent", "skills"))
	link(t, filepath.Join(root, "shared"), filepath.Join(root, "shared", "pack", "up"))
	link(t, filepath.Join(root, "work", "node_modules"), filepath.Join(root, "agent", "node_modules"))
	link(t, root, filepath.Join(root, "agent", "home"))
	got, unread := collect(t, host.Disk{Roots: []string{filepath.Join(root, "agent")}, Home: root}, filepath.ToSlash(root))
	if want := []string{"/shared/pack/bad/SKILL.md"}; !slices.Equal(names(got), want) {
		t.Errorf("got %v", names(got))
	}
	if len(unread) != 1 || unread[0].InSkill || !strings.HasSuffix(unread[0].Path, "/agent/home") {
		t.Errorf("the link to the home folder must be named and not followed: unread %v", unread)
	}
}

// The share does not exist. That it is named shows that nobody looked for it.
func TestDiskDoesNotConnectToALinkedShare(t *testing.T) {
	root := writeTree(t, map[string]string{"/agent/skills/a/SKILL.md": "x"})
	share := filepath.FromSlash("//no-such-server.invalid/share")
	link(t, share, filepath.Join(root, "agent", "skills", "share"))
	link(t, "share", filepath.Join(root, "agent", "skills", "via"))
	link(t, share, filepath.Join(root, ".linked"))
	link(t, share, filepath.Join(root, ".x", "below"))
	_, unread := collect(t, host.Disk{Roots: []string{filepath.Join(root, "agent")}, Home: root}, filepath.ToSlash(root))
	found, atHome := host.AgentHomes(root)
	if len(unread) != 2 || len(atHome) != 2 || len(found) != 0 {
		t.Errorf("unread %v, at home %v, found %v", unread, atHome, found)
	}
	for _, u := range append(unread, atHome...) {
		if !strings.Contains(u.Reason, "network share") {
			t.Errorf("%v", u)
		}
	}
}

func TestDiskReadsASkillLinkedIntoASkill(t *testing.T) {
	root := writeTree(t, map[string]string{"/s/a/SKILL.md": "x", "/x/node_modules/SKILL.md": "x", "/x/node_modules/run.js": "payload"})
	link(t, filepath.Join(root, "x", "node_modules"), filepath.Join(root, "s", "a", "lib"))
	got, unread := collect(t, host.Disk{Roots: []string{filepath.Join(root, "s")}}, filepath.ToSlash(root))
	if got["/x/node_modules/run.js"] != "payload" || len(unread) != 0 {
		t.Errorf("got %v, unread %v", names(got), unread)
	}
	// Git keeps a link as a file that holds its target. So does the scan, and a
	// link that was added after the install shows as a changed file.
	if want := filepath.ToSlash(filepath.Join(root, "x", "node_modules")); got["/s/a/lib"] != want {
		t.Errorf("the link itself is %q, want %q", got["/s/a/lib"], want)
	}
}

func TestDiskNamesALinkedSkillItCannotList(t *testing.T) {
	root := writeTree(t, map[string]string{"/s/a/SKILL.md": "x", "/x/b/SKILL.md": "x"})
	link(t, filepath.Join(root, "x", "b"), filepath.Join(root, "s", "a", "lib"))
	lock(t, filepath.Join(root, "x", "b"))
	if err := os.Chmod(filepath.Join(root, "x", "b"), 0o111); err != nil { //nolint:gosec // G302: a test folder that can be entered and not listed.
		t.Fatal(err)
	}
	_, unread := collect(t, host.Disk{Roots: []string{filepath.Join(root, "s")}}, filepath.ToSlash(root))
	if len(unread) != 1 || !unread[0].InSkill {
		t.Errorf("unread %v", unread)
	}
}

func TestDiskReadsALinkedLockFileUnderItsOwnName(t *testing.T) {
	root := writeTree(t, map[string]string{"/store/record.json": "{}"})
	link(t, filepath.Join(root, "store", "record.json"), filepath.Join(root, "home", "skills-lock.json"))
	got, _ := collect(t, host.Disk{Roots: []string{filepath.Join(root, "home", "skills-lock.json")}}, filepath.ToSlash(root))
	if got["/home/skills-lock.json"] != "{}" {
		t.Errorf("got %v", got)
	}
}

// An agent's folder that is a link to the home folder must not open all of it.
func TestAFolderThatLeadsHomeIsNotWalked(t *testing.T) {
	root := writeTree(t, map[string]string{"/.agents/skills/a/SKILL.md": "x", "/private/SKILL.md": "x"})
	link(t, root, filepath.Join(root, ".claude"))
	found, unread := host.AgentHomes(root)
	if len(found) != 1 || filepath.Base(found[0]) != ".agents" || len(unread) != 1 || !strings.HasSuffix(unread[0].Path, "/.claude") {
		t.Errorf("found %v, unread %v", found, unread)
	}
	got, unread := collect(t, host.Disk{Roots: []string{filepath.Join(root, ".claude")}, Home: root}, "")
	if len(got) != 0 || len(unread) != 1 {
		t.Errorf("got %v, unread %v", names(got), unread)
	}
}

func TestReal(t *testing.T) {
	root := writeTree(t, map[string]string{"/store/a/b/f": "x"})
	link(t, filepath.Join("..", "store"), filepath.Join(root, "links", "relative"))
	link(t, filepath.Join(root, "links", "relative", "a"), filepath.Join(root, "links", "twice"))
	for name, want := range map[string]string{
		"links/twice/b/f":  "store/a/b/f",
		"links/relative/a": "store/a",
	} {
		got, err := host.Real(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil || got != filepath.Join(root, filepath.FromSlash(want)) {
			t.Errorf("%s: got %s, %v", name, got, err)
		}
	}
}

func TestDiskNamesALinkItCannotFollow(t *testing.T) {
	root := writeTree(t, map[string]string{"/s/a/SKILL.md": "x", "/s/b/x": "x"})
	link(t, "self", filepath.Join(root, "s", "a", "self"))
	link(t, "self", filepath.Join(root, "s", "b", "self"))
	link(t, filepath.Join(root, "gone"), filepath.Join(root, "s", "a", "gone"))
	_, unread := collect(t, host.Disk{Roots: []string{filepath.Join(root, "s")}, Home: root}, filepath.ToSlash(root))
	if len(unread) != 2 || !strings.HasSuffix(unread[0].Path, "/s/a/self") || !unread[0].InSkill || !strings.HasSuffix(unread[1].Path, "/s/b/self") || unread[1].InSkill {
		t.Errorf("unread %v", unread)
	}
}

func TestDiskNamesAFolderLinkedIntoASkill(t *testing.T) {
	root := writeTree(t, map[string]string{"/s/a/SKILL.md": "x", "/elsewhere/run.js": "payload"})
	link(t, filepath.Join(root, "elsewhere"), filepath.Join(root, "s", "a", "lib"))
	_, unread := collect(t, host.Disk{Roots: []string{filepath.Join(root, "s")}}, filepath.ToSlash(root))
	if len(unread) != 1 || !unread[0].InSkill || !strings.Contains(unread[0].Path, "s/a/lib") {
		t.Errorf("unread %v", unread)
	}
}

func TestDiskNamesWhatItCannotRead(t *testing.T) {
	root := writeTree(t, map[string]string{"/s/a/SKILL.md": "x", "/s/a/secret": "x", "/s/b/x": "x"})
	lock(t, filepath.Join(root, "s", "a", "secret"))
	lock(t, filepath.Join(root, "s", "b"))
	got, unread := collect(t, host.Disk{Roots: []string{root}}, filepath.ToSlash(root))
	if len(got) != 1 || len(unread) != 2 {
		t.Fatalf("got %v, unread %v", names(got), unread)
	}
	if !strings.HasSuffix(unread[0].Path, "/s/a/secret") || !unread[0].InSkill || !strings.HasSuffix(unread[1].Path, "/s/b") || unread[1].InSkill {
		t.Errorf("unread %v", unread)
	}
}

func TestDiskDoesNotReadAHugeFile(t *testing.T) {
	root := writeTree(t, map[string]string{"/s/a/SKILL.md": "x", "/s/a/model.bin": ""})
	if err := os.Truncate(filepath.Join(root, "s", "a", "model.bin"), 65<<20); err != nil {
		t.Fatal(err)
	}
	got, unread := collect(t, host.Disk{Roots: []string{root}}, filepath.ToSlash(root))
	if len(got) != 1 || len(unread) != 1 || !strings.Contains(unread[0].Path, "model.bin") {
		t.Errorf("got %v, unread %v", names(got), unread)
	}
}

func TestDiskIgnoresARootThatIsNotThere(t *testing.T) {
	got, unread := collect(t, host.Disk{Roots: []string{filepath.Join(t.TempDir(), "gone")}}, "")
	if len(got) != 0 || len(unread) != 0 {
		t.Errorf("got %v, unread %v", got, unread)
	}
}

func TestAgentHomes(t *testing.T) {
	root := writeTree(t, map[string]string{
		// The brackets are a pattern to filepath.Glob, and a name to everyone else.
		"/me[1]/.claude/skills/x":           "",
		"/me[1]/.pi/agent/skills/x":         "",
		"/me[1]/.config/opencode/skills/x":  "",
		"/me[1]/.local/share/muse/skills/x": "",
		"/me[1]/.vscode/extensions/x":       "",
		"/me[1]/.ssh/id":                    "",
		"/me[1]/.zshrc":                     "",
		"/me[1]/Documents/skills/x":         "",
	})
	home := filepath.Join(root, "me[1]")
	found, unread := host.AgentHomes(home)
	var got []string
	for _, d := range found {
		got = append(got, strings.TrimPrefix(filepath.ToSlash(d), filepath.ToSlash(home)))
	}
	slices.Sort(got)
	if want := []string{"/.claude", "/.config/opencode", "/.local/share/muse", "/.pi", "/.vscode"}; !slices.Equal(got, want) || len(unread) != 0 {
		t.Errorf("got %v, unread %v", got, unread)
	}
}

func TestAgentHomesNamesWhatItCannotRead(t *testing.T) {
	root := writeTree(t, map[string]string{"/.locked/skills/a/SKILL.md": "x", "/.open/locked/skills/a/SKILL.md": "x", "/.open/skills/b/SKILL.md": "x"})
	for _, dir := range []string{filepath.Join(root, ".locked"), filepath.Join(root, ".open", "locked")} {
		lock(t, dir)
	}
	found, unread := host.AgentHomes(root)
	if len(found) != 1 || len(unread) != 1 || unread[0].InSkill || !strings.HasSuffix(unread[0].Path, "/.locked") {
		// The walk of .open names .open/locked itself.
		t.Errorf("found %v, unread %v", found, unread)
	}
}
