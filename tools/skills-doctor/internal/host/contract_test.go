package host_test

import (
	"archive/tar"
	"bytes"
	"context"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/hironow/dotfiles/tools/skills-doctor/fake"
	"github.com/hironow/dotfiles/tools/skills-doctor/internal/host"
	"github.com/hironow/dotfiles/tools/skills-doctor/internal/skills"
)

// collect gathers the visits, with root cut from the front of each path.
func collect(t *testing.T, s host.SkillFiles, root string) (map[string]string, []host.Unread) {
	t.Helper()
	var mu sync.Mutex
	got := map[string]string{}
	unread, err := s.Each(t.Context(), func(f host.File) {
		mu.Lock()
		defer mu.Unlock()
		name := strings.TrimPrefix(f.Path, root)
		if _, twice := got[name]; twice {
			t.Errorf("%s was visited twice", name)
		}
		got[name] = string(f.Data)
	})
	if err != nil {
		t.Fatal(err)
	}
	return got, unread
}

// theSkills is what every SkillFiles adapter must give for its own copy.
var theSkills = map[string]string{
	"/home/.agents/.skill-lock.json":                 "{}",
	"/home/.agents/skills/a/SKILL.md":                "# a",
	"/home/.agents/skills/a/node_modules/x/index.js": "x()",
	"/home/.agents/skills/a/sub/SKILL.md":            "# sub",
	"/home/.agents/skills/a/sub/run.sh":              "echo",
}

// notSkills must never be visited.
var notSkills = map[string]string{
	"/home/.agents/notes.txt":           "private",
	"/home/.agents/skills/a/.git/index": "git",
}

func TestSkillFilesContract(t *testing.T) {
	all := maps.Clone(theSkills)
	maps.Copy(all, notSkills)

	for name, open := range map[string]func(t *testing.T) (host.SkillFiles, string){
		"fake": func(*testing.T) (host.SkillFiles, string) { return fake.SkillFiles{Files: theSkills}, "" },
		"disk": func(t *testing.T) (host.SkillFiles, string) {
			root := writeTree(t, all)
			return host.Disk{Roots: []string{root}}, filepath.ToSlash(root)
		},
		"tar stream of a machine": func(t *testing.T) (host.SkillFiles, string) {
			// What the script on the machine sends: each skill folder, so the
			// files of a nested skill come twice, and the lock files.
			stream := tarOf(t, all, "/home/.agents/skills/a/", "/home/.agents/skills/a/sub/", "/home/.agents/.skill-lock.json")
			return host.TarStream(bytes.NewReader(stream)), ""
		},
	} {
		t.Run(name, func(t *testing.T) {
			files, root := open(t)
			got, unread := collect(t, files, root)
			if !maps.Equal(got, theSkills) || len(unread) != 0 {
				t.Errorf("got %v, unread %v", slices.Sorted(maps.Keys(got)), unread)
			}
			ctx, cancel := context.WithCancel(t.Context())
			cancel()
			if _, err := files.Each(ctx, func(host.File) {}); err == nil {
				t.Error("a cancelled scan reported no error")
			}
		})
	}
}

// TestLiveMachine is the contract's leg against a real Podman machine. Name a
// running one that holds a skill, and that nobody changes in the meantime, in
// SKILLS_DOCTOR_TEST_MACHINE; it is only read.
func TestLiveMachine(t *testing.T) {
	name := os.Getenv("SKILLS_DOCTOR_TEST_MACHINE")
	if name == "" {
		t.Skip("SKILLS_DOCTOR_TEST_MACHINE is not set")
	}
	got, unread := collect(t, host.Podman{}.Skills(name), "")
	skillFiles := 0
	for p := range got {
		if skills.IsSkillFile(path.Base(p)) {
			skillFiles++
		}
		if !path.IsAbs(p) {
			t.Errorf("not an absolute path: %s", p)
		}
	}
	t.Logf("%d files, %d skills", len(got), skillFiles)
	if skillFiles == 0 || len(got) == skillFiles || len(unread) != 0 {
		t.Errorf("the skills were not read to the end: unread %v", unread)
	}
	if _, err := (host.Podman{}).Skills("no-such-machine").Each(t.Context(), func(host.File) {}); err == nil {
		t.Error("a machine that does not exist was scanned")
	}
}

func TestPublishedContract(t *testing.T) {
	const content = "# published\n"
	id := skills.BlobIDs([]byte(content))[0]
	for name, open := range map[string]func(t *testing.T) host.Published{
		"fake": func(*testing.T) host.Published { return fake.Published{"owner/repo": {id: true}} },
		"git": func(t *testing.T) host.Published {
			base := t.TempDir()
			repo := filepath.Join(base, "owner", "repo.git")
			git(t, "init", "-q", repo)
			write(t, filepath.Join(repo, "SKILL.md"), content)
			git(t, "-C", repo, "add", ".")
			git(t, "-C", repo, "commit", "-q", "-m", "one")
			// The file is gone from the newest commit: the history still counts.
			git(t, "-C", repo, "rm", "-q", "SKILL.md")
			git(t, "-C", repo, "commit", "-q", "-m", "two")
			return host.Git{Base: "file://" + filepath.ToSlash(base) + "/"}
		},
	} {
		t.Run(name, func(t *testing.T) {
			p := open(t)
			ids, err := p.Objects(t.Context(), "owner/repo")
			if err != nil || !ids[id] || ids[skills.BlobIDs([]byte("other"))[0]] {
				t.Errorf("got %v, %v", ids, err)
			}
			if _, err := p.Objects(t.Context(), "owner/none"); err == nil {
				t.Error("a missing repository gave no error")
			}
		})
	}
}

func git(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "core.autocrlf=false", "-c", "core.hooksPath="}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func write(t *testing.T, name, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// writeTree writes the files under a new folder and returns its real path.
func writeTree(t *testing.T, files map[string]string) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for p, data := range files {
		write(t, filepath.Join(root, filepath.FromSlash(p)), data)
	}
	return root
}

// tarOf archives what GNU tar would for these arguments, without the leading /.
func tarOf(t *testing.T, files map[string]string, args ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := tar.NewWriter(&b)
	for _, arg := range args {
		if strings.HasSuffix(arg, "/") {
			if err := w.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: arg[1:], Mode: 0o755}); err != nil {
				t.Fatal(err)
			}
		}
		for _, p := range slices.Sorted(maps.Keys(files)) {
			if !strings.HasPrefix(p, arg) {
				continue
			}
			if err := w.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: p[1:], Size: int64(len(files[p])), Mode: 0o644}); err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte(files[p])); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
