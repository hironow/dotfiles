package releasestore

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	json "github.com/goccy/go-json/v2"
)

// release makes a stand-in release binary under root's releases directory.
func release(t *testing.T, root, id string) string {
	t.Helper()
	dir := filepath.Join(root, "releases", id)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, binaryName(hostTarget()))
	if err := os.WriteFile(path, []byte("release"), 0o755); err != nil {
		t.Fatal(err)
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return resolved
}

func TestSwitchKeepsHomesIndependent(t *testing.T) {
	root := t.TempDir()
	one, two := release(t, root, "0123456789abcdef"), release(t, root, "fedcba9876543210")
	for _, tc := range []struct{ home, path, previous string }{
		{"claude", one, ""}, {"codex", one, ""}, {"claude", two, one},
	} {
		code, previous, stderr := releaseCommand(t, "switch", "--root", root, "--home", tc.home, tc.path)
		if code != 0 || previous != tc.previous {
			t.Fatalf("switch %s: exit %d, previous %q, want %q: %s", tc.home, code, previous, tc.previous, stderr)
		}
	}
	for home, want := range map[string]string{"claude": two, "codex": one} {
		link := filepath.Join(root, "current", home, linkName())
		if got, err := os.Readlink(link); err != nil || got != want {
			t.Fatalf("%s target = %q (%v), want %q", home, got, err, want)
		}
		entries, err := os.ReadDir(filepath.Dir(link))
		if err != nil || len(entries) != 1 {
			t.Fatalf("switch left temporary files: %v (%v)", entries, err)
		}
	}
	for _, key := range []string{"", "../escape", "Upper", "has_space", "日本語", "x/y"} {
		if code, _, stderr := releaseCommand(t, "switch", "--root", root, "--home", key, one); code != 2 {
			t.Fatalf("invalid key %q exit %d, want 2: %s", key, code, stderr)
		}
	}
}

func TestLinkNamesAHomesLinkAndItsRelease(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	root := filepath.Join(data, "dotfiles", "agent-hooks")
	one := release(t, root, "0123456789abcdef")
	if code, _, stderr := releaseCommand(t, "switch", "--home", "work-a", one); code != 0 {
		t.Fatalf("switch: exit %d: %s", code, stderr)
	}
	code, out, stderr := releaseCommand(t, "link", "work-a")
	if want := filepath.Join(root, "current", "work-a", linkName()) + "\n0123456789abcdef"; code != 0 || out != want {
		t.Errorf("link: exit %d, %q, want %q: %s", code, out, want, stderr)
	}
	// A home with no link, no home, two homes, and a key that is none.
	for _, args := range [][]string{{"link", "claude"}, {"link"}, {"link", "work-a", "claude"}, {"link", "../work-a"}} {
		if code, out, stderr := releaseCommand(t, args...); code != 2 || out != "" || stderr == "" {
			t.Errorf("%q: exit %d, %q, %q", args, code, out, stderr)
		}
	}
}

func TestSwitchPointsOnlyAtAReleaseOfItsOwnRoot(t *testing.T) {
	root := t.TempDir()
	good := release(t, root, "0123456789abcdef")
	other := release(t, t.TempDir(), "0123456789abcdef")
	stray := filepath.Join(root, binaryName(hostTarget()))
	if err := os.WriteFile(stray, []byte("not a release"), 0o755); err != nil {
		t.Fatal(err)
	}
	short := release(t, root, "0123abc")
	notReleases := []string{stray, other, short, filepath.Join(filepath.Dir(good), "other-name")}
	// An uppercase ID names the same directory where the filesystem folds
	// case, so there it resolves to the release itself and is accepted.
	if !foldsCase(t, root) {
		notReleases = append(notReleases, release(t, root, "0123456789ABCDEF"))
	}
	// given paths that are not one of this root's releases
	for _, path := range notReleases {
		// when a home is switched to one, then it is refused, and no link is made
		if code, _, _ := releaseCommand(t, "switch", "--root", root, "--home", "claude", path); code != 2 {
			t.Errorf("switch to %s: exit %d, want 2", path, code)
		}
	}
	if _, err := os.Lstat(filepath.Join(root, "current", "claude", linkName())); err == nil {
		t.Error("a refused switch made the link")
	}
	// the control: this root's release
	if code, _, stderr := releaseCommand(t, "switch", "--root", root, "--home", "claude", good); code != 0 {
		t.Fatalf("switch to a release: exit %d: %s", code, stderr)
	}
}

func TestSwitchRefusesEscapingReleaseSymlink(t *testing.T) {
	// A resolved root (macOS's temporary directory is under a link), so
	// only resolving the whole target can tell where the release is.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	good := release(t, root, "0123456789abcdef")
	if code, _, stderr := releaseCommand(t, "switch", "--root", root, "--home", "claude", good); code != 0 {
		t.Fatalf("initial switch exit %d: %s", code, stderr)
	}
	outside := release(t, t.TempDir(), "fedcba9876543210")
	escape := filepath.Join(root, "releases", "fedcba9876543210")
	if err := os.Symlink(filepath.Dir(outside), escape); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := releaseCommand(t, "switch", "--root", root, "--home", "claude", filepath.Join(escape, binaryName(hostTarget()))); code != 2 {
		t.Fatalf("escaping switch exit %d, want 2: %s", code, stderr)
	}
	if got, err := os.Readlink(filepath.Join(root, "current", "claude", linkName())); err != nil || got != good {
		t.Fatalf("refused switch changed link to %q (%v), want %q", got, err, good)
	}
}

func TestSwitchUsesRootFlag(t *testing.T) {
	root := t.TempDir()
	path := release(t, root, "0123456789abcdef")
	if code, _, stderr := releaseCommand(t, "switch", "--root", root, "--home", "claude", path); code != 0 {
		t.Fatalf("switch --root exit %d: %s", code, stderr)
	}
	if code, _, _ := releaseCommand(t, "switch", "--into", root, "--home", "claude", path); code != 2 {
		t.Fatalf("obsolete --into exit %d, want 2", code)
	}
}

// linkCase is one row of testdata/link-cases.json, which sync's link switch
// (scripts/agent_hook_wiring.py) reads too, so both keep one rule.
type linkCase struct {
	Name string `json:"name"`
	Make []struct {
		File    string `json:"file"`
		Dir     string `json:"dir"`
		Symlink string `json:"symlink"`
		To      string `json:"to"`
	} `json:"make"`
	Target string  `json:"target"`
	Want   *string `json:"want"`
}

// hostName rewrites the POSIX binary name the shared cases are written
// with into this host's, so one table serves both sides and both OSes.
func hostName(path string) string {
	if binaryName(hostTarget()) == "agent-hook" {
		return path
	}
	return strings.ReplaceAll(path, "agent-hook", binaryName(hostTarget()))
}

func TestSwitchFollowsTheSharedLinkCases(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "link-cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var table struct {
		About string     `json:"about"`
		Cases []linkCase `json:"cases"`
	}
	if err := json.Unmarshal(data, &table, json.RejectUnknownMembers(true)); err != nil || len(table.Cases) == 0 {
		t.Fatalf("link cases: %v", err)
	}
	for _, c := range table.Cases {
		t.Run(c.Name, func(t *testing.T) {
			// given the case's files below a data root
			base := t.TempDir()
			root := filepath.Join(base, "root")
			if err := os.MkdirAll(root, 0o755); err != nil {
				t.Fatal(err)
			}
			t.Setenv("XDG_STATE_HOME", filepath.Join(base, "state"))
			for _, entry := range c.Make {
				switch {
				case entry.File != "":
					path := filepath.Join(root, hostName(entry.File))
					mustMkdir(t, filepath.Dir(path))
					if err := os.WriteFile(path, []byte("release"), 0o755); err != nil {
						t.Fatal(err)
					}
				case entry.Dir != "":
					mustMkdir(t, filepath.Join(root, hostName(entry.Dir)))
				case entry.Symlink != "":
					path := filepath.Join(root, hostName(entry.Symlink))
					mustMkdir(t, filepath.Dir(path))
					if err := os.Symlink(hostName(entry.To), path); err != nil {
						t.Fatal(err)
					}
				}
			}
			// when the link is switched to the case's target
			code, _, stderr := releaseCommand(t, "switch", "--root", root, "--home", "k", filepath.Join(root, hostName(c.Target)))
			link := filepath.Join(root, "current", "k", linkName())
			// then a refusal leaves no link, and a release is linked as resolved
			if c.Want == nil {
				if _, err := os.Lstat(link); code != 2 || !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("exit %d, link %v; want a refusal and no link: %s", code, err, stderr)
				}
				return
			}
			resolvedRoot, err := filepath.EvalSymlinks(root)
			if err != nil {
				t.Fatal(err)
			}
			got, err := os.Readlink(link)
			if code != 0 || err != nil || got != filepath.Join(resolvedRoot, hostName(*c.Want)) {
				t.Fatalf("exit %d, link %q (%v); want %q: %s", code, got, err, filepath.Join(resolvedRoot, hostName(*c.Want)), stderr)
			}
		})
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

// isolatedSwitchState is the state directory a switch locks and reads
// journals in, below an isolated XDG_STATE_HOME.
func isolatedSwitchState(t *testing.T) string {
	t.Helper()
	base := t.TempDir()
	t.Setenv("XDG_STATE_HOME", base)
	dir := filepath.Join(base, "dotfiles", "agent-hooks")
	mustMkdir(t, dir)
	return dir
}

func TestSwitchRefusesWhileAJournalIsPending(t *testing.T) {
	root := t.TempDir()
	target := release(t, root, "0123456789abcdef")
	state := isolatedSwitchState(t)
	// given a registration change sync left unfinished
	if err := os.WriteFile(filepath.Join(state, "switch-work-a.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	// when a switch runs, then it refuses, naming the journal, and links nothing
	code, _, stderr := releaseCommand(t, "switch", "--root", root, "--home", "claude", target)
	if _, err := os.Lstat(filepath.Join(root, "current", "claude", linkName())); code != 2 || !strings.Contains(stderr, "switch-work-a.json") || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("exit %d, link %v: %s; want a refusal naming the journal", code, err, stderr)
	}
}

func TestSwitchSyncsWhatItCreatesAndRenames(t *testing.T) {
	root := t.TempDir()
	target := release(t, root, "0123456789abcdef")
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	disk := &recordingDisk{releases: resolvedRoot}
	// when a first switch makes current/ and current/claude/
	if _, err := switchLink(disk, resolvedRoot, "claude", target); err != nil {
		t.Fatal(err)
	}
	// then each new directory's parent is synced, then the rename, then its
	// directory, so the link reaches the disk named
	if len(disk.steps) != 4 || disk.steps[0] != "sync-dir ." || disk.steps[1] != "sync-dir current" ||
		!strings.HasPrefix(disk.steps[2], "rename current/claude/."+linkName()+"-") || !strings.HasSuffix(disk.steps[2], " current/claude/"+linkName()) ||
		disk.steps[3] != "sync-dir current/claude" {
		t.Fatalf("steps %q", disk.steps)
	}
}

// foldsCase reports whether dir's filesystem treats two names that differ
// only in case as one, as Windows and the default macOS volume do.
func foldsCase(t *testing.T, dir string) bool {
	t.Helper()
	lower := filepath.Join(dir, ".case-probe")
	if err := os.WriteFile(lower, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(lower)
	_, err := os.Stat(filepath.Join(dir, ".CASE-PROBE"))
	return err == nil
}
