package fake_test

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

func TestCommandsFindsOnlyWhatThisMachineHas(t *testing.T) {
	t.Parallel()
	commands := fake.NewCommands()
	commands.Install("git", fake.Reply{Stdout: "git version 2.56.0"})

	path, err := commands.Look("git")
	if err != nil || path == "" {
		t.Fatalf("Look(git) = %q, %v; want the installed tool", path, err)
	}
	if _, err := commands.Look("brew"); err == nil {
		t.Error("Look(brew) found a tool that was never installed")
	}
}

func TestCommandsAnswersWithWhatTheToolWasGivenToSay(t *testing.T) {
	t.Parallel()
	commands := fake.NewCommands()
	commands.Install("ca-doctor", fake.Reply{Stdout: "WARN ca-roots - look", ExitCode: 1})

	out, err := commands.Run(context.Background(), "ca-doctor", "--summary")
	if err != nil {
		t.Fatalf("Run() = %v, want the tool's own answer", err)
	}
	if out.Stdout != "WARN ca-roots - look" || out.ExitCode != 1 {
		t.Errorf("Run() = %+v, want the installed reply", out)
	}
	if got := commands.Calls(); len(got) != 1 || got[0].Name != "ca-doctor" ||
		len(got[0].Args) != 1 || got[0].Args[0] != "--summary" {
		t.Errorf("Calls() = %+v, want the one call with its argument", got)
	}
}

func TestRunningAToolThisMachineLacksIsAnError(t *testing.T) {
	t.Parallel()
	commands := fake.NewCommands()
	if _, err := commands.Run(context.Background(), "ollama"); err == nil {
		t.Error("Run() of a tool that is not installed returned no error")
	}
}

func TestAToolThatHangsEndsWithItsTime(t *testing.T) {
	commands := fake.NewCommands()
	commands.Install("slow", fake.Reply{Hangs: true})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := commands.Run(ctx, "slow"); !errors.Is(err, context.Canceled) {
		t.Errorf("it ended with %v", err)
	}
}

func TestAToolCanBeGivenAFailureToStart(t *testing.T) {
	t.Parallel()
	commands := fake.NewCommands()
	boom := errors.New("fork/exec: permission denied")
	commands.Install("icacls", fake.Reply{StartErr: boom})

	if _, err := commands.Run(context.Background(), "icacls", "x"); !errors.Is(err, boom) {
		t.Errorf("Run() = %v, want the failure the tool was given", err)
	}
}

func TestFilesReadsOnlyWhatWasPutIn(t *testing.T) {
	t.Parallel()
	files := fake.NewFiles(map[string]string{
		"/home/x/.claude/settings.json": `{"env":{}}`,
		"/home/x/.claude/skills/review": "# skill\n",
	})

	body, err := files.ReadFile("/home/x/.claude/settings.json")
	if err != nil || string(body) != `{"env":{}}` {
		t.Fatalf("ReadFile() = %q, %v", body, err)
	}
	if _, err := files.ReadFile("/home/x/.codex/config.toml"); err == nil {
		t.Error("ReadFile() of a file that was never put in returned no error")
	}
}

func TestFilesKnowsItsDirectories(t *testing.T) {
	t.Parallel()
	files := fake.NewFiles(map[string]string{
		"/home/x/.claude/skills/review/SKILL.md": "# review\n",
		"/home/x/.claude/skills/tdd/SKILL.md":    "# tdd\n",
	})

	info, err := files.Stat("/home/x/.claude/skills")
	if err != nil || !info.Exists || !info.IsDir {
		t.Fatalf("Stat(dir) = %+v, %v; want an existing directory", info, err)
	}
	names, err := files.ListDir("/home/x/.claude/skills")
	if err != nil {
		t.Fatalf("ListDir() = %v", err)
	}
	if len(names) != 2 || names[0] != "review" || names[1] != "tdd" {
		t.Errorf("ListDir() = %v, want the two skills, sorted", names)
	}
	missing, err := files.Stat("/home/x/.gemini")
	if err != nil {
		t.Fatalf("Stat(missing) = %v, want no error for a path that is simply not there", err)
	}
	if missing.Exists {
		t.Error("Stat() claims a path exists that was never put in")
	}
}

func TestAPathGoesThroughALinkToAFolder(t *testing.T) {
	t.Parallel()
	files := fake.NewFiles(map[string]string{"/m/24.1.0/bin/node": "", "/m/24.1.0/lib/x": ""})
	files.Link("/m/24", "/m/24.1.0")
	files.Link("/m/latest", "/m/24")
	for name, want := range map[string]port.FileInfo{
		"/m/24/bin/node":     {Exists: true, Executable: true},
		"/m/latest/bin/node": {Exists: true, Executable: true},
		"/m/latest/lib":      {Exists: true, IsDir: true},
		"/m/24/bin/npm":      {},
		"/m/240/bin/node":    {},
	} {
		if got, err := files.Stat(name); err != nil || got != want {
			t.Errorf("Stat(%s) = %+v, %v; want %+v", name, got, err, want)
		}
	}
	if got, err := files.Target("/m/latest/bin/node"); err != nil || filepath.ToSlash(got) != "/m/24.1.0/bin/node" {
		t.Errorf("Target() = %q, %v; want the file behind both links", got, err)
	}
}

func TestARemovalGoesThroughALinkOnTheWayAndNotThroughTheLastOne(t *testing.T) {
	t.Parallel()
	files := fake.NewFiles(map[string]string{"/opt/node/lib/x": "", "/opt/node/lib/y": ""})
	files.Link("/m/20", "/opt/node")
	if err := files.Remove("/m/20/lib/x"); err != nil {
		t.Error(err)
	}
	if err := files.Remove("/m/20"); err != nil {
		t.Error(err)
	}
	for name, want := range map[string]bool{"/opt/node/lib/x": false, "/opt/node/lib/y": true, "/m/20": false} {
		if got, err := files.Stat(name); err != nil || got.Exists != want {
			t.Errorf("Stat(%s) = %+v, %v; want it there = %v", name, got, err, want)
		}
	}
}

func TestARemovalBelowAFolderGoesThroughNoLink(t *testing.T) {
	t.Parallel()
	files := fake.NewFiles(map[string]string{"/m/20/x": "", "/m/20/y": "", "/out/x": ""})
	files.Link("/m/linked", "/out")
	files.Link("/m/20/last", "/out/x")
	files.Link("/m/20/scope", "/out")
	files.Link("/alias", "/m")
	for _, name := range []string{"linked/x", "../out/x", "."} {
		if err := files.RemoveBelow("/m", name); err == nil {
			t.Errorf("RemoveBelow(%s) = nil, want an error", name)
		}
	}
	for _, name := range []string{"linked/gone", "20"} {
		if err := files.RemoveEmptyBelow("/m", name); err == nil {
			t.Errorf("RemoveEmptyBelow(%s) = nil, want an error", name)
		}
	}
	if err := errors.Join(files.RemoveBelow("/alias", "20/x"), files.RemoveBelow("/alias", "20/last"), files.RemoveEmptyBelow("/alias", "20/gone"), files.RemoveEmptyBelow("/m", "20/scope")); err != nil {
		t.Error(err)
	}
	for name, want := range map[string]bool{"/m/20/x": false, "/m/20/last": false, "/m/20/scope": false, "/m/20/y": true, "/out/x": true} {
		if got, err := files.Stat(name); err != nil || got.Exists != want {
			t.Errorf("Stat(%s) = %+v, %v; want it there = %v", name, got, err, want)
		}
	}
}

// The limit is the one of filepath.EvalSymlinks.
func TestAPathGoesThroughAsManyLinksAsEvalSymlinksAllows(t *testing.T) {
	t.Parallel()
	files := fake.NewFiles(map[string]string{"/m/0": ""})
	for i := range 256 {
		files.Link(fmt.Sprintf("/m/%d", i+1), fmt.Sprintf("/m/%d", i))
	}
	if got, err := files.Target("/m/255"); err != nil || filepath.ToSlash(got) != "/m/0" {
		t.Errorf("Target() through 255 links = %q, %v; want the file behind them", got, err)
	}
	if got, err := files.Target("/m/256"); err == nil {
		t.Errorf("Target() through 256 links = %q; want an error", got)
	}
}

func TestACircleOfLinksIsAnError(t *testing.T) {
	t.Parallel()
	files := fake.NewFiles(nil)
	files.Link("/m/24", "/m/latest")
	files.Link("/m/latest", "/m/24")
	if got, err := files.Target("/m/24"); err == nil || got != "" {
		t.Errorf("Target() = %q, %v; want an error, as filepath.EvalSymlinks has it", got, err)
	}
	if got, err := files.Stat("/m/24/bin/node"); err == nil || got.Exists {
		t.Errorf("Stat() = %+v, %v; want an error", got, err)
	}
}

func TestPersistedEnvKeepsTheTwoScopesApart(t *testing.T) {
	t.Parallel()
	env := fake.NewPersistedEnv()
	env.Set(port.Machine, "Path", `C:\Windows\System32`)
	env.Set(port.User, "Path", `C:\Users\x\scoop\shims`)

	machine, ok, err := env.Get(port.Machine, "Path")
	if err != nil || !ok || machine != `C:\Windows\System32` {
		t.Fatalf("Get(Machine, Path) = %q, %v, %v", machine, ok, err)
	}
	user, ok, err := env.Get(port.User, "Path")
	if err != nil || !ok || user != `C:\Users\x\scoop\shims` {
		t.Fatalf("Get(User, Path) = %q, %v, %v", user, ok, err)
	}
	if _, ok, err := env.Get(port.User, "CLAUDE_CODE_GIT_BASH_PATH"); err != nil || ok {
		t.Errorf("Get() of an unset variable = %v, %v; want not set and no error", ok, err)
	}
}

func TestFilesAreFoundByAPatternBelowAFolder(t *testing.T) {
	t.Parallel()
	files := fake.NewFiles(map[string]string{"/a/x/1/f.json": "", "/a/w/1/f.json": "", "/a/x/f.json": "", "/b/x/1/f.json": ""})
	got, err := files.Glob("/a", "*/*/f.json")
	if err != nil || len(got) != 2 || got[0] != "w/1/f.json" || got[1] != "x/1/f.json" {
		t.Errorf("Glob() = %q, %v; want the two files, sorted, from the folder on", got, err)
	}
	if got, err := files.Glob("/gone", "*"); err != nil || got != nil {
		t.Errorf("Glob() of no folder = %q, %v; want none", got, err)
	}
}
