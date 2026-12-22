package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/skills-doctor/fake"
	"github.com/hironow/dotfiles/tools/skills-doctor/internal/host"
	"github.com/hironow/dotfiles/tools/skills-doctor/internal/skills"
)

// aBadRepository is one of the embedded record's publishers.
const aBadRepository = "vendoredverdigris/solidity-foundry-kit"

func writeHome(t *testing.T, files map[string]string) string {
	t.Helper()
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range files {
		p := filepath.Join(home, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(strings.ReplaceAll(data, "$HOME", filepath.ToSlash(home))), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

// runIn runs the doctor on home with fakes for everything outside the disk.
func runIn(t *testing.T, home string, p ports, args ...string) (int, string) {
	t.Helper()
	if p.published == nil {
		p.published = fake.Published{}
	}
	if p.machines == nil {
		p.machines = fake.Machines{}
	}
	p.now = time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	code := run(t.Context(), append([]string{"--home", home}, args...), &out, p)
	return code, out.String()
}

func want(t *testing.T, out string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(out, p) {
			t.Errorf("no %q in\n%s", p, out)
		}
	}
}

const pdfLock = `{"version":3,"skills":{"pdf":{"source":"anthropics/skills","sourceType":"github","sourceUrl":"https://github.com/anthropics/skills.git"}}}`

func TestACleanMachine(t *testing.T) {
	home := writeHome(t, map[string]string{".agents/skills/pdf/SKILL.md": "# pdf", ".agents/.skill-lock.json": pdfLock})
	code, out := runIn(t, home, ports{})
	if code != 0 {
		t.Errorf("exit %d", code)
	}
	want(t, out, "OK   skills-incident", "OK   skills-scan - this machine: 1 skill folders, 1 files", "OK   skills-source - this machine: 1 recorded", "INFO skills-coverage", "not a clean bill of health")
}

func TestAMaliciousSkillInAProject(t *testing.T) {
	home := writeHome(t, map[string]string{
		".claude.json":                             `{"projects":{"$HOME/work/app":{},"/":{},"$HOME":{}}}`,
		"work/app/skills-lock.json":                `{"version":1,"skills":{"foundry":{"source":"` + aBadRepository + `","sourceType":"github"}}}`,
		"work/app/.agents/skills/foundry/SKILL.md": "# foundry",
		"work/app/.agents/skills/foundry/node_modules/@tsconfig/strictest/index.js": "eval(runInThisContext(inflateRawSync(x)))",
		"work/app/node_modules/not-installed-by-the-cli/skills/ignored/SKILL.md":    "x",
		"private-notes/SKILL.md": "outside every project",
	})
	code, out := runIn(t, home, ports{})
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	want(t, out, "WARN skills-indicator", "/work/app/.agents/skills/foundry:", "node_modules/@tsconfig/strictest/index.js", "WARN skills-source", aBadRepository, "INFO skills-skipped")
	if strings.Contains(out, "private-notes") || strings.Contains(out, "ignored") || strings.Contains(out, "OK   skills-scan") {
		t.Errorf("got\n%s", out)
	}
}

func TestTheOtherAccountsProjectsAreScanned(t *testing.T) {
	home := writeHome(t, map[string]string{
		".claude-work-a/.claude.json": `{"projects":{"$HOME/p":{}}}`,
		"p/.claude/skills/x/SKILL.md": "uses dxgibudget.exe",
	})
	if code, out := runIn(t, home, ports{}); code != 1 || !strings.Contains(out, "/p/.claude/skills/x:") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestRootAddsAFolder(t *testing.T) {
	home := writeHome(t, map[string]string{"backup/x/SKILL.md": "uses dxgibudget.exe"})
	if code, _ := runIn(t, home, ports{}); code != 0 {
		t.Errorf("without --root: exit %d", code)
	}
	if code, out := runIn(t, home, ports{}, "--root", filepath.Join(home, "backup")); code != 1 || !strings.Contains(out, "/backup/x:") {
		t.Errorf("exit %d\n%s", code, out)
	}
	for _, wide := range []string{home, filepath.Dir(home), filepath.Join(home, "gone")} {
		if code, out := runIn(t, home, ports{}, "--root", wide); code != 2 || !strings.Contains(out, "ERR  skills-arguments") {
			t.Errorf("--root %s: exit %d\n%s", wide, code, out)
		}
	}
}

func TestABrokenLockIsNotIgnored(t *testing.T) {
	home := writeHome(t, map[string]string{".agents/skills/pdf/SKILL.md": "# pdf", ".agents/.skill-lock.json": "{"})
	code, out := runIn(t, home, ports{})
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	want(t, out, "WARN skills-unread", ".skill-lock.json")
}

func TestALockFileInsideASkillIsAlsoContent(t *testing.T) {
	home := writeHome(t, map[string]string{
		".agents/skills/x/SKILL.md":         "# x",
		".agents/skills/x/skills-lock.json": `{"version":1,"skills":{},"note":"dxgibudget.exe"}`,
	})
	code, out := runIn(t, home, ports{})
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	want(t, out, "WARN skills-indicator", "skills-lock.json")
}

func TestARecordOfProjectsThatCannotBeReadIsNamed(t *testing.T) {
	home := writeHome(t, map[string]string{".agents/skills/pdf/SKILL.md": "# pdf", ".claude-b/.claude.json": "{"})
	code, out := runIn(t, home, ports{})
	if code != 1 {
		t.Errorf("malformed: exit %d", code)
	}
	want(t, out, "WARN skills-unread", ".claude-b/.claude.json")

	home = writeHome(t, map[string]string{".agents/skills/pdf/SKILL.md": "# pdf", ".claude.json/is-a-folder": ""})
	if code, out := runIn(t, home, ports{}); code != 1 || !strings.Contains(out, "WARN skills-unread") {
		t.Errorf("unreadable: exit %d\n%s", code, out)
	}
}

func TestAProjectThatCannotBeReachedIsNamed(t *testing.T) {
	home := writeHome(t, map[string]string{
		".agents/skills/pdf/SKILL.md": "# pdf",
		".claude.json":                `{"projects":{"$HOME/loop":{},"$HOME/gone":{}}}`,
	})
	if err := os.Symlink("loop", filepath.Join(home, "loop")); err != nil {
		t.Skipf("no symlink here: %v", err)
	}
	_, out := runIn(t, home, ports{})
	want(t, out, "INFO skills-unsearched", "/loop")
	if strings.Contains(out, "/gone") {
		t.Errorf("a project that is gone was named:\n%s", out)
	}
}

func TestTheFoldersAreJudgedByTheirRealPath(t *testing.T) {
	home := writeHome(t, map[string]string{"work/skills/x/SKILL.md": "# x"})
	outside := t.TempDir()
	for name, target := range map[string]string{"to-home": home, "alias": filepath.Join(home, "work")} {
		if err := os.Symlink(target, filepath.Join(outside, name)); err != nil {
			t.Skipf("no symlink here: %v", err)
		}
	}
	if code, out := runIn(t, home, ports{}, "--root", filepath.Join(outside, "to-home")); code != 2 {
		t.Errorf("a link to the home folder: exit %d\n%s", code, out)
	}
	// The home folder can be a link itself, and then its real path is the home.
	if code, out := runIn(t, filepath.Join(outside, "to-home"), ports{}, "--root", home); code != 2 {
		t.Errorf("the real path of a linked home: exit %d\n%s", code, out)
	}
	if code, out := runIn(t, home, ports{}, "--root", filepath.Join(outside, "alias")); code != 0 || !strings.Contains(out, "1 skill folders") {
		t.Errorf("a link to a project: exit %d\n%s", code, out)
	}
	if code, out := runIn(t, filepath.Join(home, "no-such-home"), ports{}); code != 2 {
		t.Errorf("a home that does not exist: exit %d\n%s", code, out)
	}
}

func TestUpstream(t *testing.T) {
	home := writeHome(t, map[string]string{
		".agents/skills/pdf/SKILL.md": "# pdf", ".agents/skills/mine/SKILL.md": "# mine", ".agents/.skill-lock.json": pdfLock,
		"skills-lock.json": `{"version":1,"skills":{"gone":{"source":"o/gone","sourceType":"github"}}}`,
	})
	same := fake.Published{"anthropics/skills": {skills.BlobIDs([]byte("# pdf"))[0]: true}}

	code, out := runIn(t, home, ports{published: same}, "--upstream")
	if code != 0 {
		t.Errorf("exit %d", code)
	}
	want(t, out, "OK   skills-upstream - 1 installed", "INFO skills-unrecorded", "/.agents/skills/mine")
	if strings.Contains(out, "o/gone") {
		t.Errorf("a repository with no installed skill was read:\n%s", out)
	}

	code, out = runIn(t, home, ports{published: fake.Published{"anthropics/skills": {}}}, "--upstream")
	if code != 1 {
		t.Errorf("changed: exit %d", code)
	}
	want(t, out, "WARN skills-upstream", "SKILL.md")

	code, out = runIn(t, home, ports{}, "--upstream")
	if code != 1 {
		t.Errorf("unreadable: exit %d", code)
	}
	want(t, out, "WARN skills-upstream", "unverified", "repository not found")
}

// notAsked fails the test when the doctor reaches for the network or a machine.
type notAsked struct{ t *testing.T }

func (n notAsked) Objects(context.Context, string) (map[string]bool, error) {
	n.t.Error("a repository was read without --upstream")
	return nil, errors.New("not asked")
}

func (n notAsked) List(context.Context) ([]host.Machine, error) {
	n.t.Error("the machines were listed without --podman")
	return nil, errors.New("not asked")
}

func (n notAsked) Skills(string) host.SkillFiles {
	return fake.SkillFiles{Err: errors.New("not asked")}
}

func TestUpstreamFindsASkillThatIsInstalledAsALink(t *testing.T) {
	home := writeHome(t, map[string]string{"store/pdf/SKILL.md": "# changed", ".agents/skills/.k": "", ".agents/.skill-lock.json": pdfLock})
	if err := os.Symlink(filepath.Join(home, "store", "pdf"), filepath.Join(home, ".agents", "skills", "pdf")); err != nil {
		t.Skipf("no symlink here: %v", err)
	}
	code, out := runIn(t, home, ports{published: fake.Published{"anthropics/skills": {}}}, "--upstream")
	if code != 1 || !strings.Contains(out, "WARN skills-upstream") || !strings.Contains(out, "/store/pdf") || strings.Contains(out, "not installed") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestTheNetworkIsUsedOnlyWhenAsked(t *testing.T) {
	home := writeHome(t, map[string]string{".agents/skills/pdf/SKILL.md": "# pdf", ".agents/.skill-lock.json": pdfLock})
	_, out := runIn(t, home, ports{published: notAsked{t}, machines: notAsked{t}})
	want(t, out, "--upstream", "--podman")
}

func TestPodman(t *testing.T) {
	home := writeHome(t, map[string]string{".agents/skills/pdf/SKILL.md": "# pdf"})
	machines := fake.Machines{
		All: []host.Machine{{Name: "clean", Running: true}, {Name: "bad", Running: true}, {Name: "off"}, {Name: "gone", Running: true}},
		Files: map[string]fake.SkillFiles{
			"clean": {Files: map[string]string{"/var/a/SKILL.md": "x"}},
			"bad":   {Files: map[string]string{"/var/b/SKILL.md": "dxgibudget.exe"}},
			"gone":  {Files: map[string]string{"/var/c/SKILL.md": "x"}, Err: errors.New("removed during the scan")},
		},
	}
	code, out := runIn(t, home, ports{machines: machines}, "--podman")
	if code != 1 {
		t.Errorf("exit %d", code)
	}
	want(t, out, "OK   skills-scan - Podman machine clean: 1 skill", "WARN skills-indicator - Podman machine bad: /var/b:",
		"WARN skills-podman - Podman machine off: not running", "WARN skills-podman - Podman machine gone: removed during the scan")
	if strings.Contains(out, "OK   skills-scan - Podman machine gone") {
		t.Errorf("a scan that failed was reported as clean:\n%s", out)
	}

	machines = fake.Machines{
		All: []host.Machine{{Name: "bad-lock", Running: true}, {Name: "broken-lock", Running: true}, {Name: "half", Running: true}},
		Files: map[string]fake.SkillFiles{
			"bad-lock":    {Files: map[string]string{"/var/a/SKILL.md": "x", "/var/skills-lock.json": `{"skills":{"foundry":{"source":"` + aBadRepository + `","sourceType":"github"}}}`}},
			"broken-lock": {Files: map[string]string{"/var/b/SKILL.md": "x", "/var/skills-lock.json": "{"}},
			"half":        {Files: map[string]string{"/var/c/SKILL.md": "dxgibudget.exe", "/var/d/skills-lock.json": `{"skills":{"pdf":{"source":"anthropics/skills","sourceType":"github"}}}`}, Err: errors.New("the stream broke")},
		},
	}
	code, out = runIn(t, home, ports{machines: machines}, "--podman")
	if code != 1 {
		t.Errorf("locks: exit %d", code)
	}
	want(t, out, "WARN skills-source - Podman machine bad-lock:", aBadRepository, "WARN skills-unread - Podman machine broken-lock:",
		"WARN skills-indicator - Podman machine half: /var/c:", "WARN skills-podman - Podman machine half: the stream broke")
	if strings.Contains(out, "OK   skills-source - Podman machine half") {
		t.Errorf("a scan that failed was reported as clean:\n%s", out)
	}

	if code, out := runIn(t, home, ports{machines: fake.Machines{Err: errors.New("no podman")}}, "--podman"); code != 1 || !strings.Contains(out, "WARN skills-podman") {
		t.Errorf("no podman: exit %d\n%s", code, out)
	}
	if code, out := runIn(t, home, ports{}, "--podman"); code != 0 || !strings.Contains(out, "INFO skills-podman") {
		t.Errorf("no machine: exit %d\n%s", code, out)
	}
}

func TestArguments(t *testing.T) {
	home := t.TempDir()
	if code, out := runIn(t, home, ports{}, "--fix"); code != 2 || !strings.Contains(out, "usage:") {
		t.Errorf("unknown flag: exit %d\n%s", code, out)
	}
	if code, _ := runIn(t, home, ports{}, "extra"); code != 2 {
		t.Errorf("extra argument: exit %d", code)
	}
	if code, out := runIn(t, home, ports{}, "--help"); code != 0 || !strings.Contains(out, "never runs") {
		t.Errorf("help: exit %d\n%s", code, out)
	}
	if code, out := runIn(t, home, ports{}, "--source", t.TempDir()); code != 1 || !strings.Contains(out, "WARN skills-build") || strings.Contains(out, "skills-scan") {
		t.Errorf("stale binary: exit %d\n%s", code, out)
	}
	if code, out := runIn(t, home, ports{}, "--source", "."); strings.Contains(out, "skills-build") {
		t.Errorf("current source: exit %d\n%s", code, out)
	}
}
