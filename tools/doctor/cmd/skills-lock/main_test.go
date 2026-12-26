package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

const (
	public  = "example/public-skills"
	private = "example/private-skills"
)

// bench is a user's home and a checkout, both thrown away, with fakes for
// every program.
type bench struct {
	*user
	checkout string
	commands *fake.Commands
	terminal *fake.Terminal
	out, err bytes.Buffer
	system   string
}

func newBench(t *testing.T, declared ...skills.Record) *bench {
	t.Helper()
	b := &bench{user: newUser(t), checkout: t.TempDir(), commands: fake.NewCommands(), terminal: &fake.Terminal{}, system: "linux"}
	text, err := skills.RenderDeclaration(declared)
	b.must(err)
	b.file(skills.Declaration, string(text))
	b.file(skills.CliVersionFile, "1.2.3\n")
	b.file(homes.Declaration, `{"homes": [{"key": "p", "folder": ".claude", "kind": "claude", "skills": true}, {"key": "o", "folder": ".codex", "kind": "codex", "skills": false}]}`)
	return b
}

// file writes a file of the checkout.
func (b *bench) file(name, text string) {
	b.t.Helper()
	path := filepath.Join(b.checkout, filepath.FromSlash(name))
	b.must(os.MkdirAll(filepath.Dir(path), 0o755))
	b.must(os.WriteFile(path, []byte(text), 0o644))
}

func (b *bench) declaration() string {
	text, err := os.ReadFile(filepath.Join(b.checkout, filepath.FromSlash(skills.Declaration)))
	b.must(err)
	return string(text)
}

func (b *bench) run(line string) int {
	b.t.Helper()
	command, err := skills.ParseArguments(strings.Fields(line))
	b.must(err)
	b.out.Reset()
	b.err.Reset()
	t := &tool{
		disk: system.Folders{}, commands: b.commands, terminal: b.terminal, out: &b.out, err: &b.err,
		root: b.checkout, user: b.home, env: []string{"HOME=" + b.home}, os: b.system, token: b.placer(nil).token,
	}
	return t.do(command)
}

// wantRun runs a command line and compares its exit code and the parts of
// what it says.
func (b *bench) wantRun(line string, exit int, out, stderr []string) {
	b.t.Helper()
	if got := b.run(line); got != exit {
		b.t.Errorf("%s: exit %d, want %d\n%s%s", line, got, exit, &b.out, &b.err)
	}
	for _, part := range out {
		if !strings.Contains(b.out.String(), part) {
			b.t.Errorf("%s: stdout has no %q:\n%s", line, part, &b.out)
		}
	}
	for _, part := range stderr {
		if !strings.Contains(b.err.String(), part) {
			b.t.Errorf("%s: stderr has no %q:\n%s", line, part, &b.err)
		}
	}
	if len(stderr) == 0 && b.err.Len() > 0 {
		b.t.Errorf("%s: stderr says %s", line, &b.err)
	}
}

// ran are the calls of the skills CLI and of Rex, as one line each.
func (b *bench) ran() []string {
	var lines []string
	for _, command := range b.terminal.Commands {
		lines = append(lines, strings.Join(command, " "))
	}
	return lines
}

func (b *bench) wantRan(lines ...string) {
	b.t.Helper()
	if got := b.ran(); !slices.Equal(got, lines) {
		b.t.Errorf("it ran %q, want %q", got, lines)
	}
}

// cliLock writes the skills CLI's lock: a folder, its source and its hash.
func (b *bench) cliLock(entries ...[3]string) {
	b.t.Helper()
	var lines []string
	for _, e := range entries {
		lines = append(lines, `"`+e[0]+`": {"source": "`+e[1]+`", "skillPath": "skills/`+e[0]+`/SKILL.md", "skillFolderHash": "`+e[2]+`"}`)
	}
	b.put(skills.MachineLock, `{"version": 3, "skills": {`+strings.Join(lines, ",")+`}}`)
}

func declare(folder, source string) skills.Record {
	return skills.Record{
		InstalledDir: folder, UpstreamName: folder, LockKey: folder, Source: source,
		SkillPath: "skills/" + folder + "/SKILL.md", SkillFolderHash: "deadbeef", ResolvedBy: "installed",
	}
}

func TestCheck(t *testing.T) {
	newBench(t, declare("review", skills.SelfSource), declare("tdd", public)).
		wantRun("check", 0, []string{"✅ no third-party skill collides"}, nil)
	newBench(t, declare("review", skills.SelfSource), declare("review", public)).
		wantRun("check", 1, nil, []string{"shadow a hironow/skills name: review"})
}

func TestEveryCommandNeedsTheDeclaration(t *testing.T) {
	for _, line := range []string{"check", "dump", "restore", "update", "update --only x", "place"} {
		b := newBench(t)
		b.file(skills.Declaration, "{")
		b.wantRun(line, 1, nil, []string{"❌ cannot read dump/harness/skill-lock.json"})
		b.wantRan()
	}
}

func TestOnlyDumpDoesWithoutTheDeclaration(t *testing.T) {
	b := dumping(t)
	b.must(os.Remove(filepath.Join(b.checkout, filepath.FromSlash(skills.Declaration))))
	for _, line := range []string{"check", "restore", "update", "update --only a", "place"} {
		b.wantRun(line, 1, nil, []string{"❌ cannot read dump/harness/skill-lock.json: there is no such file, or nothing in it"})
	}
	b.wantRan()
	b.commands.Install("gh", fake.Reply{Stdout: "false\n"})
	b.wantRun("dump", 0, []string{"✅ dumped 2 skills"}, nil)
	if text := b.declaration(); !strings.Contains(text, public) {
		t.Errorf("it declared %s", text)
	}
}

// A link in the store that leads to no folder is no skill: restore brings it,
// and dump does not declare it.
func TestABrokenLinkInTheStoreIsNoSkill(t *testing.T) {
	needsLinks(t)
	b := dumping(t, declare("a", public))
	b.must(os.RemoveAll(b.path(".agents/skills/a")))
	b.must(os.Symlink("gone", b.path(".agents/skills/a")))
	b.commands.Install("gh", fake.Reply{Stdout: "false\n"})
	b.run("dump")
	if strings.Contains(b.declaration(), public) {
		t.Errorf("it declared a skill the store does not hold:\n%s", b.declaration())
	}
	b = dumping(t, declare("a", public))
	b.must(os.RemoveAll(b.path(".agents/skills/a")))
	b.must(os.Symlink("gone", b.path(".agents/skills/a")))
	b.terminal.Do = func([]string) int { return 1 }
	b.run("restore")
	if ran := b.ran(); len(ran) == 0 || !strings.Contains(ran[0], " add ") {
		t.Errorf("restore ran %q, want the skill added", ran)
	}
}

// dumping is a machine whose store holds one skill from a public source and
// one from a private one.
func dumping(t *testing.T, committed ...skills.Record) *bench {
	b := newBench(t, committed...)
	b.skill(".agents/skills/a", "v1")
	b.skill(".agents/skills/b", "v1")
	b.cliLock([3]string{"b", private, "2"}, [3]string{"a", public, "1"})
	return b
}

func TestDumpNamesNoPrivateSource(t *testing.T) {
	b := dumping(t, declare("a", public), declare("b", private))
	b.commands.Install("gh", fake.Reply{Stdout: "true\n"})
	b.wantRun("dump", 0, []string{"✅ dumped 0 skills"}, []string{"withheld from the public declaration (private source): a, b"})
	if strings.Contains(b.declaration(), private) {
		t.Errorf("the declaration names it:\n%s", b.declaration())
	}
	b.commands.Install("gh", fake.Reply{Stdout: "false\n"})
	b.wantRun("dump", 0, []string{"✅ dumped 2 skills (0 from hironow/skills)"}, nil)
	records, err := skills.ParseDeclaration([]byte(b.declaration()))
	if err != nil || len(records) != 2 || records[0].InstalledDir != "a" || records[0].SkillFolderHash != "1" {
		t.Errorf("it declared %+v (%v)", records, err)
	}
	asked := b.commands.Calls()[0].Args
	if !slices.Equal(asked, []string{"api", "--hostname", "github.com", "repos/" + private, "--jq", ".private"}) {
		t.Errorf("it asked %q", asked)
	}
}

func TestDumpWritesNothingWhenItCannotTell(t *testing.T) {
	for name, reply := range map[string]*fake.Reply{
		"no gh":         nil,
		"not logged in": {ExitCode: 1, Stdout: "false"},
		"no answer":     {Stdout: "null"},
		"broken gh":     {StartErr: errors.New("no permission")},
	} {
		t.Run(name, func(t *testing.T) {
			b := dumping(t, declare("a", public))
			if reply != nil {
				b.commands.Install("gh", *reply)
			}
			before := b.declaration()
			b.wantRun("dump", 1, nil, []string{"could not confirm that these sources are public", private + ", " + public})
			if b.declaration() != before {
				t.Error("it wrote the declaration")
			}
		})
	}
}

func TestDumpRefusesToLoseOneOfOurs(t *testing.T) {
	b := dumping(t, declare("a", skills.SelfSource))
	b.commands.Install("gh", fake.Reply{Stdout: "false"})
	before := b.declaration()
	b.wantRun("dump", 1, nil, []string{"refusing to commit the loss; --allow-self-drop overrides): a"})
	if b.declaration() != before {
		t.Error("it wrote the declaration")
	}
	b.wantRun("dump --allow-self-drop", 0, []string{"✅ dumped 2 skills"}, nil)
}

func TestDumpNeedsALockThatNamesSkills(t *testing.T) {
	b := newBench(t, declare("a", public))
	before := b.declaration()
	b.wantRun("dump", 1, nil, []string{"names no skill, so there is nothing to declare"})
	b.put(skills.MachineLock, "{")
	b.wantRun("dump", 1, nil, []string{"names no skill, so there is nothing to declare"})
	b.put(skills.MachineLock, `{"skills": {}}`)
	b.wantRun("dump", 1, nil, []string{"names no skill, so there is nothing to declare"})
	if b.declaration() != before {
		t.Error("it wrote the declaration")
	}
}

func TestDumpReportsACollisionInWhatItWrote(t *testing.T) {
	b := newBench(t)
	b.skill(".agents/skills/review", "v1")
	b.skill(".agents/skills/mp-review", "v1")
	b.put(skills.MachineLock, `{"skills": {
		"review":    {"source": "hironow/skills", "skillPath": "review/SKILL.md", "skillFolderHash": "1"},
		"mp-review": {"source": "`+public+`", "skillPath": "skills/review/SKILL.md", "skillFolderHash": "2"},
		"ghost":     {"source": "`+public+`", "skillPath": "skills/ghost/SKILL.md", "skillFolderHash": "3"}}}`)
	b.commands.Install("gh", fake.Reply{Stdout: "false"})
	b.wantRun("dump", 1, []string{"dumped 2 skills (1 from hironow/skills)"}, []string{"❌ name collisions: review", "skipping unresolved lock entry: 'ghost'"})
}

// installs makes the skills CLI put the skill it is asked for into the store.
func (b *bench) installs(command []string) int {
	if i := slices.Index(command, "-s"); i > 0 {
		b.skill(".agents/skills/"+command[i+1], "v1")
	}
	return 0
}

func TestRestoreInstallsWhatIsMissingOursLastAndPlacesIt(t *testing.T) {
	b := newBench(t, declare("review", skills.SelfSource), declare("tdd", public), declare("there", public))
	b.skill(".agents/skills/there", "v1")
	b.terminal.Do = b.installs
	b.wantRun("restore --copy", 0, []string{"⬇️  tdd <- " + public, "✅ store restore done (0 failures)", "copied 3"}, []string{"Rex CLI not installed"})
	b.wantRan("bunx skills@1.2.3 add "+public+" -g -s tdd -y -a universal", "bunx skills@1.2.3 add hironow/skills -g -s review -y -a universal")
	if got := b.shows(".claude/skills/review"); got != "v1" {
		t.Errorf("the home shows %s", got)
	}
	if !slices.Equal(b.terminal.Envs[0], []string{"HOME=" + b.home}) {
		t.Errorf("the CLI got %q", b.terminal.Envs[0])
	}
}

func TestRestoreTriesTheFolderOfASkillTheCliDidNotFind(t *testing.T) {
	b := newBench(t, declare("tdd", public))
	b.terminal.Do = func(command []string) int {
		if len(b.terminal.Commands) == 1 {
			return 1
		}
		return b.installs(command)
	}
	b.wantRun("restore --copy", 0, []string{"↪️  tdd: retrying from " + public + "/skills"}, []string{"Rex CLI not installed"})
	b.wantRan("bunx skills@1.2.3 add "+public+" -g -s tdd -y -a universal", "bunx skills@1.2.3 add "+public+"/skills -g -s tdd -y -a universal")
}

func TestRestoreReportsWhatItCouldNotInstallAndPlacesTheRest(t *testing.T) {
	b := newBench(t, declare("gone", public), declare("there", public))
	b.skill(".agents/skills/there", "v1")
	b.terminal.Do = func([]string) int { return 1 }
	b.commands.Install("rex", fake.Reply{})
	b.wantRun("restore --copy", 1, []string{"⚠️ store restore done (1 failures)", "copied 1"}, []string{"❌ restore failed: gone", "not in the store (run restore): gone"})
	if len(b.ran()) != 2 {
		t.Errorf("Rex ran after a failure: %q", b.ran())
	}
}

func TestRestoreInstallsNothingWithoutAVersionOrALockItCanRead(t *testing.T) {
	for name, spoil := range map[string]func(*bench){
		"no version": func(b *bench) { b.file(skills.CliVersionFile, "") },
		"no lock":    func(b *bench) { b.put(skills.MachineLock, "{") },
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t, declare("review", public), declare("gone", public))
			b.store("v1")
			spoil(b)
			b.wantRun("restore --copy", 1, []string{"copied    .claude/review"}, []string{"❌ nothing was installed into the store"})
			b.wantRan()
		})
	}
}

func TestRestoreHandsOverToRexWhereItIsInstalled(t *testing.T) {
	for _, code := range []int{0, 3} {
		b := newBench(t)
		b.commands.Install("rex", fake.Reply{})
		b.terminal.Do = func([]string) int { return code }
		b.wantRun("restore", code, nil, nil)
		b.wantRan("/fake/bin/rex skill setup")
	}
}

func TestRex(t *testing.T) {
	b := newBench(t)
	b.wantRun("rex-status", 1, nil, []string{"Rex CLI not installed"})
	b.commands.Install("rex", fake.Reply{})
	b.wantRun("rex-setup --dry-run", 0, nil, nil)
	b.wantRan("/fake/bin/rex skill setup --dry-run")
}

func TestRexInsideTheAppAndRexThatDoesNotStart(t *testing.T) {
	const inApp = "/Applications/Rex.app/Contents/Helpers/Rex Server.rex/Contents/MacOS/rex"
	b := newBench(t)
	b.commands.Install(inApp, fake.Reply{})
	b.wantRun("rex-status", 1, nil, []string{"Rex CLI not installed"})
	b.system = "darwin"
	b.wantRun("rex-status", 0, nil, nil)
	b.wantRan("/fake/bin/" + inApp + " skill status")
	b.terminal.StartErr = errors.New("no permission")
	b.wantRun("rex-status", 1, nil, []string{"❌ rex did not start: no permission"})
	b.skill(".agents/skills/x", "v1")
	b.wantRun("update", 1, nil, []string{"❌ bunx did not start: no permission", "skills update reported failures"})
}

func TestUpdatePlacesWhatTheStoreHoldsAlsoAfterAFailure(t *testing.T) {
	for code, stderr := range map[int][]string{0: nil, 1: {"skills update reported failures"}} {
		b := newBench(t, declare("review", skills.SelfSource))
		b.store("v1")
		b.terminal.Do = func([]string) int { return code }
		b.wantRun("update --copy", code, []string{"copied    .claude/review"}, stderr)
		b.wantRan("bunx skills@1.2.3 update -g -y")
	}
	b := newBench(t, declare("gone", public))
	b.wantRun("update --copy", 1, nil, []string{"not in the store (run restore): gone"})
	b.file(skills.CliVersionFile, "")
	b.wantRun("update --copy", 1, nil, []string{"must hold one version"})
}

func TestUpdateOneMovesOnlyThatSkill(t *testing.T) {
	b := newBench(t, declare("absent", public), declare("review", skills.SelfSource))
	b.store("v1")
	b.terminal.Do = func([]string) int {
		b.store("v2")
		b.cliLock([3]string{"review", skills.SelfSource, "c0ffee"})
		return 0
	}
	b.wantRun("update --only review --copy", 0, []string{"✅ review: deadbeef -> c0ffee", "copied    .claude/review"}, nil)
	b.wantRan("bunx skills@1.2.3 update review -g -y")
	records, err := skills.ParseDeclaration([]byte(b.declaration()))
	if err != nil || records[0] != declare("absent", public) || records[1].SkillFolderHash != "c0ffee" {
		t.Errorf("it declared %+v (%v)", records, err)
	}
	if got := b.shows(".claude/skills/review"); got != "v2" {
		t.Errorf("the home shows %s", got)
	}
	b.wantRun("update --only review --copy", 0, []string{"✅ review is already at its upstream HEAD (c0ffee)"}, nil)
}

func TestUpdateOneRefusesWhatItCannotMove(t *testing.T) {
	for name, c := range map[string]struct {
		skill string
		spoil func(*bench)
		says  string
		ran   int
	}{
		"not declared":      {"unknown", func(*bench) {}, "unknown is not a declared skill", 0},
		"not in the store":  {"absent", func(*bench) {}, "absent is not in this store; run `just restore-skills-lock` first", 0},
		"no version":        {"review", func(b *bench) { b.file(skills.CliVersionFile, "") }, "must hold one version", 0},
		"the CLI fails":     {"review", func(b *bench) { b.terminal.Do = func([]string) int { return 1 } }, "skills update failed for review", 1},
		"the CLI says none": {"review", func(b *bench) { b.cliLock([3]string{"other", public, "1"}) }, "skills update failed for review", 1},
		"another source":    {"review", func(b *bench) { b.cliLock([3]string{"review", public, "c0ffee"}) }, "bunx skills@1.2.3 update review -g -y", 0},
		"a broken lock":     {"review", func(b *bench) { b.put(skills.MachineLock, "{") }, "cannot read the lock of the skills CLI", 0},
		"the CLI breaks it": {"review", func(b *bench) {
			b.terminal.Do = func([]string) int { b.put(skills.MachineLock, "{"); return 0 }
		}, "cannot read the lock of the skills CLI", 1},
	} {
		t.Run(name, func(t *testing.T) {
			b := newBench(t, declare("absent", public), declare("review", skills.SelfSource))
			b.store("v1")
			b.cliLock([3]string{"review", skills.SelfSource, "c0ffee"})
			before := b.declaration()
			c.spoil(b)
			b.wantRun("update --copy --only "+c.skill, 1, nil, []string{c.says})
			if b.declaration() != before || len(b.ran()) != c.ran {
				t.Errorf("it declared %s and ran %q", b.declaration(), b.ran())
			}
		})
	}
}

func TestPlaceNeedsTheDeclaredHomes(t *testing.T) {
	b := newBench(t, declare("review", public))
	b.store("v1")
	b.file(homes.Declaration, `{"homes": []}`)
	b.wantRun("place --copy", 1, nil, []string{"cannot read dump/harness/agent-homes.json"})
	b.must(os.Remove(filepath.Join(b.checkout, filepath.FromSlash(homes.Declaration))))
	b.wantRun("place --copy", 1, nil, []string{"cannot read dump/harness/agent-homes.json"})
}

func TestPlaceReplacesAnEditOnlyByForceAndOnlyInDeclaredHomes(t *testing.T) {
	b := newBench(t, declare("review", public))
	b.must(os.MkdirAll(b.path(".codex"), 0o755))
	b.store("v1")
	b.skill(".claude/skills/review", "mine")
	b.wantRun("place --copy", 1, []string{"kept (differs from the store; --force replaces): .claude/review"}, nil)
	b.wantRun("place --copy --force", 0, []string{"refreshed .claude/review"}, nil)
	if got := b.shows(".claude/skills/review"); got != "v1" {
		t.Errorf("the home shows %s", got)
	}
	if _, err := os.Stat(b.path(".codex/skills")); err == nil {
		t.Error("it placed into a home that takes no skills")
	}
}

func TestTheCommandLine(t *testing.T) {
	if got := run([]string{"--help"}); got != 0 {
		t.Errorf("--help: exit %d", got)
	}
	if got := run([]string{"install"}); got != 2 {
		t.Errorf("an unknown command: exit %d", got)
	}
	t.Setenv("SKILLS_LOCK_HOME", t.TempDir())
	if got := run([]string{"place", "--root", t.TempDir()}); got != 1 {
		t.Errorf("a folder that is no checkout: exit %d", got)
	}
}

var _ port.Terminal = (*fake.Terminal)(nil)
