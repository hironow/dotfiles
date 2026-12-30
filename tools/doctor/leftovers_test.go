package main

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/hironow/dotfiles/tools/doctor/fake"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// rig is a machine in memory, with a prune that writes to out.
type rig struct {
	pruner
	files    *fake.Files
	commands *fake.Commands
	terminal *fake.Terminal
	registry *fake.PersistedEnv
	hooks    *fake.Hooks
	out      *strings.Builder
}

func newRig(contents map[string]string) *rig {
	r := &rig{
		files:    fake.NewFiles(contents),
		commands: fake.NewCommands(),
		terminal: &fake.Terminal{},
		registry: fake.NewPersistedEnv(),
		hooks:    fake.NewHooks(),
		out:      &strings.Builder{},
	}
	r.pruner = pruner{
		doctor: &doctor{
			commands: r.commands, files: r.files, persisted: r.registry, hooks: r.hooks, home: "/home/x",
			host: machine.Host{OS: machine.Linux},
		},
		removal: r.files, terminal: r.terminal, out: r.out,
	}
	return r
}

func (r *rig) has(t *testing.T, name string, want bool) {
	t.Helper()
	if r.exists(name) != want {
		t.Errorf("%s is there = %v, want %v\n%s", name, !want, want, r.out)
	}
}

const nodes = "/m/installs/node/"

// roguesOnBothSystems has codex as npm puts it on Windows, claude as on Unix,
// and packages that must stay.
func roguesOnBothSystems() *rig {
	r := newRig(map[string]string{
		nodes + "24.15.0/node_modules/@openai/codex/package.json":    "{}",
		nodes + "24.15.0/node_modules/@openai/.codex-Ab12/codex.exe": "",
		nodes + "24.15.0/codex":                                                  "",
		nodes + "24.15.0/codex.cmd":                                              "",
		nodes + "24.15.0/codex.ps1":                                              "",
		nodes + "24.15.0/node_modules/leftpad/package.json":                      "{}",
		nodes + "22.9.0/lib/node_modules/@anthropic-ai/claude-code/package.json": "{}",
		nodes + "22.9.0/lib/node_modules/@anthropic-ai/other/package.json":       "{}",
		nodes + "22.9.0/bin/claude":                                              "",
		nodes + "22.9.0/bin/node":                                                "",
	})
	r.commands.Install("mise", fake.Reply{Stdout: "/m/installs/node/24.15.0\n"})
	return r
}

func TestANpmCopyIsFoundInBothLayouts(t *testing.T) {
	t.Parallel()
	got := roguesOnBothSystems().npmRogue().Sweep()
	want := []string{"22.9.0:@anthropic-ai/claude-code:claude", "24.15.0:@openai/codex:codex"}
	if !slices.Equal(got.Findings, want) || got.Unanswered != nil {
		t.Errorf("sweep = %+v, want %q", got, want)
	}
}

func TestACopyCountsOnceWhateverNamesItsNodeVersionHas(t *testing.T) {
	t.Parallel()
	r := roguesOnBothSystems()
	for _, alias := range []string{"24", "24.15", "latest"} {
		r.files.Link(nodes+alias, nodes+"24.15.0")
		r.has(t, nodes+alias+"/node_modules/@openai/codex/package.json", true)
	}
	want := []string{"22.9.0:@anthropic-ai/claude-code:claude", "24.15.0:@openai/codex:codex"}
	if got := r.npmRogue().Sweep(); !slices.Equal(got.Findings, want) || got.Unanswered != nil {
		t.Errorf("sweep = %+v, want %q", got, want)
	}
	if exit := r.npmGlobals(); exit != 0 || !strings.HasSuffix(r.out.String(), "2 removed, 0 still there\n") {
		t.Errorf("prune = %d, %q", exit, r.out)
	}
	r.has(t, nodes+"latest/node_modules/@openai/codex", false)
}

func TestANodeVersionInACircleOfLinksIsNotLost(t *testing.T) {
	t.Parallel()
	r := roguesOnBothSystems()
	r.files.Link(nodes+"24", nodes+"latest")
	r.files.Link(nodes+"latest", nodes+"24")
	versions := []string{"22.9.0", "24", "24.15.0", "latest"}
	if got, err := r.nodeVersions(nodes); err != nil || !slices.Equal(got, versions) {
		t.Errorf("nodeVersions() = %q, %v; want %q", got, err, versions)
	}
	copies := []string{"22.9.0:@anthropic-ai/claude-code:claude", "24.15.0:@openai/codex:codex"}
	if got := r.npmRogue().Sweep(); !slices.Equal(got.Findings, copies) || got.Unanswered != nil {
		t.Errorf("sweep = %+v, want %q", got, copies)
	}
}

func TestANodeFolderThatCannotBeFoundIsNotACleanMachine(t *testing.T) {
	t.Parallel()
	cases := map[string]fake.Reply{
		"mise fails":              {Stderr: "no node", ExitCode: 1},
		"mise says something":     {Stdout: "/usr/local\n"},
		"the folder is not there": {Stdout: "/gone/installs/node/24\n"},
	}
	for name, reply := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := roguesOnBothSystems()
			r.commands.Install("mise", reply)
			if sweep := r.npmRogue().Sweep(); len(sweep.Unanswered) != 1 || sweep.Findings != nil {
				t.Errorf("sweep = %+v, want only the reason", sweep)
			}
			if exit := r.npmGlobals(); exit != 1 || !strings.Contains(r.out.String(), "nothing was removed") {
				t.Errorf("prune = %d, %q; want a refusal", exit, r.out)
			}
			r.has(t, nodes+"24.15.0/codex", true)
		})
	}
	if sweep := newRig(nil).npmRogue().Sweep(); sweep.Findings != nil || sweep.Unanswered != nil {
		t.Errorf("without mise: sweep = %+v, want nothing", sweep)
	}
}

func TestAPruneRemovesTheNpmCopiesAndNothingElse(t *testing.T) {
	t.Parallel()
	r := roguesOnBothSystems()
	if exit := r.npmGlobals(); exit != 0 {
		t.Errorf("exit = %d, want 0\n%s", exit, r.out)
	}
	for _, gone := range []string{
		"24.15.0/node_modules/@openai", "24.15.0/codex", "24.15.0/codex.cmd", "24.15.0/codex.ps1",
		"22.9.0/lib/node_modules/@anthropic-ai/claude-code", "22.9.0/bin/claude",
	} {
		r.has(t, nodes+gone, false)
	}
	for _, kept := range []string{
		"24.15.0/node_modules/leftpad", "22.9.0/lib/node_modules/@anthropic-ai/other", "22.9.0/bin/node",
	} {
		r.has(t, nodes+kept, true)
	}
	reshim := func() int {
		count := 0
		for _, call := range r.commands.Calls() {
			if slices.Equal(call.Args, []string{"reshim"}) {
				count++
			}
		}
		return count
	}
	if reshim() != 1 || !strings.Contains(r.out.String(), "2 removed, 0 still there") {
		t.Errorf("reshims = %d, output = %q", reshim(), r.out)
	}
	// The second run has nothing to do.
	if exit := r.npmGlobals(); exit != 0 || reshim() != 1 || !strings.HasSuffix(r.out.String(), "0 removed, 0 still there\n") {
		t.Errorf("second prune = %d with %d reshims: %q", exit, reshim(), r.out)
	}
}

func TestAFailedRemovalLeavesTheRestOfThatCopy(t *testing.T) {
	t.Parallel()
	const node = "24.15.0/"
	const pkg = node + "node_modules/@openai/codex"
	for _, busy := range []string{pkg + "/package.json", node + "codex.cmd"} {
		r := roguesOnBothSystems()
		r.files.Use(nodes + busy)
		if exit := r.npmGlobals(); exit != 1 {
			t.Fatalf("prune = %d, want a failure", exit)
		}
		r.has(t, nodes+node+"codex.ps1", true)
		r.has(t, nodes+node+"node_modules/@openai/.codex-Ab12/codex.exe", true)
		if busy == node+"codex.cmd" {
			r.has(t, nodes+pkg, false)
			r.has(t, nodes+node+"codex", false)
			if !strings.Contains(r.out.String(), "already removed: "+pkg+", "+node+"codex\n") {
				t.Errorf("missing list of removed names: %s", r.out)
			}
		} else {
			r.has(t, nodes+node+"codex", true)
			if strings.Contains(r.out.String(), "already removed:") {
				t.Errorf("nothing of the busy copy was removed: %s", r.out)
			}
		}
	}
}

func TestAPruneLeavesTheStarterAndTheJunctionToAnOutsideScope(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	node, outside := filepath.Join(root, "installs/node/20"), filepath.Join(root, "elsewhere")
	scope := filepath.Join(node, "node_modules/@openai")
	starter := filepath.Join(node, "codex.cmd")
	manifest := filepath.Join(outside, "codex/package.json")
	if err := errors.Join(
		os.MkdirAll(filepath.Dir(scope), 0o750),
		os.MkdirAll(filepath.Dir(manifest), 0o750),
		os.WriteFile(starter, nil, 0o600),
		os.WriteFile(manifest, nil, 0o600),
	); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		if out, err := exec.CommandContext(t.Context(), "cmd", "/c", "mklink", "/J", scope, outside).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v: %s", err, out)
		}
	} else if err := os.Symlink(outside, scope); err != nil {
		t.Fatal(err)
	}
	r := onDisk(node)
	if exit := r.npmGlobals(); exit != 1 || !strings.Contains(r.out.String(), "removed nothing of it: a link leads to") {
		t.Errorf("prune = %d, %s", exit, r.out)
	}
	for _, file := range []string{starter, scope, manifest} {
		if _, err := os.Lstat(file); err != nil {
			t.Error(err)
		}
	}
}

func TestACopyInUseIsNamedAndTheNextOneIsStillRemoved(t *testing.T) {
	t.Parallel()
	for _, open := range []string{"22.9.0/lib/node_modules/@anthropic-ai/claude-code/package.json", "22.9.0/bin/claude"} {
		r := roguesOnBothSystems()
		r.files.Use(nodes + open)
		if exit := r.npmGlobals(); exit != 1 {
			t.Errorf("exit = %d, want 1: a copy is still there", exit)
		}
		r.has(t, nodes+"24.15.0/node_modules/@openai/codex", false)
		if text := r.out.String(); !strings.Contains(text, "could NOT remove @anthropic-ai/claude-code from node 22.9.0") ||
			!strings.Contains(text, "1 removed, 1 still there") {
			t.Errorf("output = %q", text)
		}
	}
	// What npm left of an earlier cleanup shadows nothing.
	r := roguesOnBothSystems()
	r.files.Use(nodes + "24.15.0/node_modules/@openai/.codex-Ab12/codex.exe")
	if exit := r.npmGlobals(); exit != 0 {
		t.Errorf("exit = %d, want 0\n%s", exit, r.out)
	}
}

// linkedCopies has codex in node 20 on the real disk, below a data folder of
// mise that is behind a link itself. The folder that a case names is the link
// `to`, and what it stands for is there. It returns the machine and that place.
func linkedCopies(t *testing.T, linked, to string) (r *rig, behind string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	behind = filepath.Join(root, filepath.FromSlash(to))
	installs := filepath.Join(root, "data/installs/node")
	link := filepath.Join(installs, filepath.FromSlash(linked))
	below := "20/lib/node_modules/@openai/codex"[len(linked):]
	if err := errors.Join(
		os.MkdirAll(filepath.Join(behind, below), 0o750),
		os.WriteFile(filepath.Join(behind, below, "package.json"), nil, 0o600),
		os.MkdirAll(filepath.Dir(link), 0o750),
	); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(os.Symlink(behind, link), os.Symlink(filepath.Join(root, "data"), filepath.Join(root, "mise"))); err != nil {
		t.Skipf("this host makes no symbolic links: %v", err)
	}
	return onDisk(filepath.Join(root, "mise/installs/node/20")), filepath.Join(behind, below)
}

// onDisk is a machine with the real disk, where mise names this node version.
func onDisk(node string) *rig {
	r := newRig(nil)
	r.doctor.files, r.removal = system.Files{}, system.Folders{}
	r.commands.Install("mise", fake.Reply{Stdout: node + "\n"})
	return r
}

func TestAPruneLeavesACopyThatALinkKeepsOutsideTheFolderOfMise(t *testing.T) {
	t.Parallel()
	for _, linked := range []string{"20", "20/lib/node_modules", "20/lib/node_modules/@openai"} {
		t.Run(linked, func(t *testing.T) {
			t.Parallel()
			r, codex := linkedCopies(t, linked, "elsewhere")
			exit := r.npmGlobals()
			if _, err := os.Stat(filepath.Join(codex, "package.json")); err != nil {
				t.Errorf("the prune went through the link: %v", err)
			}
			text := r.out.String()
			if exit != 1 || !strings.Contains(text, "left @openai/codex in node 20 and removed nothing of it: a link leads to "+filepath.ToSlash(codex)+",") ||
				!strings.HasSuffix(text, "0 removed, 1 still there\n") {
				t.Errorf("prune = %d, %q", exit, text)
			}
			if got := r.npmRogue().Sweep(); !slices.Equal(got.Findings, []string{"20:@openai/codex:codex"}) || got.Unanswered != nil {
				t.Errorf("sweep = %+v, want the copy", got)
			}
		})
	}
}

func TestAPruneRemovesACopyBehindALinkInTheFolderOfMise(t *testing.T) {
	t.Parallel()
	for _, linked := range []string{"20", "20/lib/node_modules", "20/lib/node_modules/@openai"} {
		t.Run(linked, func(t *testing.T) {
			t.Parallel()
			r, codex := linkedCopies(t, linked, "data/installs/node/store/20")
			exit := r.npmGlobals()
			if _, err := os.Lstat(codex); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("the copy is still there: %v", err)
			}
			if text := r.out.String(); exit != 0 || !strings.HasSuffix(text, "1 removed, 0 still there\n") {
				t.Errorf("prune = %d, %q", exit, text)
			}
		})
	}
}

// The package is mise's here, but a link leads out of the folder on the way to
// its starter and to what npm left.
func TestAPruneTouchesNoStarterAndNoLeftoverOutsideTheFolderOfMise(t *testing.T) {
	t.Parallel()
	for starter, want := range map[string]struct {
		exit int
		said string
	}{
		"codex": {1, "elsewhere/bin/codex, which is not mise's"},
		"other": {0, "1 removed, 0 still there\n"},
	} {
		t.Run(starter, func(t *testing.T) {
			t.Parallel()
			root := t.TempDir()
			node, elsewhere := filepath.Join(root, "installs/node/20"), filepath.Join(root, "elsewhere")
			codex, leftover := filepath.Join(node, "lib/node_modules/@openai/codex"), filepath.Join(elsewhere, "node_modules/@openai/.codex-Ab12")
			if err := errors.Join(
				os.MkdirAll(codex, 0o750), os.MkdirAll(leftover, 0o750), os.MkdirAll(filepath.Join(elsewhere, "bin", starter), 0o750),
			); err != nil {
				t.Fatal(err)
			}
			if err := errors.Join(
				os.Symlink(filepath.Join(elsewhere, "bin"), filepath.Join(node, "bin")),
				os.Symlink(filepath.Join(elsewhere, "node_modules"), filepath.Join(node, "node_modules")),
				os.Symlink("gone", filepath.Join(node, "codex.cmd")),
			); err != nil {
				t.Skipf("this host makes no symbolic links: %v", err)
			}
			r := onDisk(node)
			if exit := r.npmGlobals(); exit != want.exit || !strings.Contains(r.out.String(), want.said) {
				t.Errorf("prune = %d, %q; want %d and %q", exit, r.out, want.exit, want.said)
			}
			for _, kept := range []string{filepath.Join(elsewhere, "bin", starter), leftover} {
				if _, err := os.Stat(kept); err != nil {
					t.Errorf("the prune went through a link: %v", err)
				}
			}
			for _, mine := range []string{codex, filepath.Join(node, "codex.cmd")} {
				if _, err := os.Lstat(mine); (err == nil) != (want.exit == 1) {
					t.Errorf("%s: %v; a copy goes as a whole or stays as a whole", filepath.Base(mine), err)
				}
			}
		})
	}
}

func TestAPruneRemovesAPackageThatIsALinkAndNotWhatIsBehindIt(t *testing.T) {
	t.Parallel()
	r, codex := linkedCopies(t, "20/lib/node_modules/@openai/codex", "elsewhere")
	scope := filepath.Join(filepath.Dir(codex), "data/installs/node/20/lib/node_modules/@openai")
	if err := os.Mkdir(filepath.Join(scope, "other"), 0o750); err != nil {
		t.Fatal(err)
	}
	exit := r.npmGlobals()
	if _, err := os.Stat(filepath.Join(codex, "package.json")); err != nil {
		t.Errorf("the prune went through the link: %v", err)
	}
	if left, err := (system.Files{}).ListDir(scope); err != nil || !slices.Equal(left, []string{"other"}) {
		t.Errorf("the scope holds %q (%v), want only the other package", left, err)
	}
	if text := r.out.String(); exit != 0 || !strings.HasSuffix(text, "1 removed, 0 still there\n") {
		t.Errorf("prune = %d, %q", exit, text)
	}
	if got := r.npmRogue().Sweep(); got.Findings != nil || got.Unanswered != nil {
		t.Errorf("sweep = %+v, want nothing left", got)
	}
}

// secretive is a disk with a folder that this user may not open, and one where
// nobody can follow the links.
type secretive struct {
	*fake.Files
	closed, tangled string
}

func (s secretive) Stat(name string) (port.FileInfo, error) {
	if strings.HasPrefix(name, s.closed+"/") {
		return port.FileInfo{}, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrPermission}
	}
	return s.Files.Stat(name)
}

func (s secretive) ListDir(name string) ([]string, error) {
	if strings.HasPrefix(name+"/", s.closed+"/") {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrPermission}
	}
	return s.Files.ListDir(name)
}

func (s secretive) Target(name string) (string, error) {
	if strings.HasPrefix(name+"/", s.tangled+"/") {
		return "", errors.New("not a directory")
	}
	return s.Files.Target(name)
}

func TestACopyThatTheDiskDoesNotShowInFullStaysAsAWhole(t *testing.T) {
	t.Parallel()
	const node = nodes + "22.9.0"
	for name, c := range map[string]struct {
		disk secretive
		said string
	}{
		"a starter": {secretive{closed: node + "/bin", tangled: "-"}, "22.9.0/bin/claude is there (open " + node + "/bin: permission denied)"},
		"a folder":  {secretive{closed: node + "/node_modules", tangled: "-"}, "22.9.0/node_modules/@anthropic-ai/claude-code is there (stat "},
		"the place": {secretive{closed: "-", tangled: node + "/bin"}, "22.9.0/bin/claude really is (not a directory)"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			r := roguesOnBothSystems()
			c.disk.Files = r.files
			r.doctor.files = c.disk
			exit, text := r.npmGlobals(), r.out.String()
			if exit != 1 || !strings.Contains(text, "left @anthropic-ai/claude-code in node 22.9.0") || !strings.Contains(text, c.said) ||
				!strings.HasSuffix(text, "1 removed, 1 still there\n") {
				t.Errorf("prune = %d, %q; want %q", exit, text, c.said)
			}
			for _, kept := range []string{"/bin/claude", "/lib/node_modules/@anthropic-ai/claude-code/package.json"} {
				if got, err := r.files.Stat(node + kept); err != nil || !got.Exists {
					t.Errorf("%s is gone (%v)", kept, err)
				}
			}
		})
	}
}

// loud is a disk that takes a name in both cases and lists it in capitals.
type loud struct{ *fake.Files }

func (l loud) ListDir(name string) ([]string, error) {
	names, err := l.Files.ListDir(name)
	for i := range names {
		names[i] = strings.ToUpper(names[i])
	}
	return names, err
}

func TestAPartThatTheDiskListsInAnotherCaseIsThere(t *testing.T) {
	t.Parallel()
	r := roguesOnBothSystems()
	r.doctor.files = loud{r.files}
	if exit := r.npmGlobals(); exit != 0 || !strings.HasSuffix(r.out.String(), "2 removed, 0 still there\n") {
		t.Errorf("prune = %d, %q", exit, r.out)
	}
	for _, gone := range []string{"24.15.0/node_modules/@openai/codex", "24.15.0/codex.cmd", "22.9.0/bin/claude"} {
		r.has(t, nodes+gone, false)
	}
}

func TestAReshimThatFailedIsLeftToThePerson(t *testing.T) {
	t.Parallel()
	r := roguesOnBothSystems()
	r.commands.Install("mise", fake.Reply{Stdout: "/m/installs/node/24.15.0\n", Stderr: "locked", ExitCode: 0})
	r.commands.Answer("mise", []string{"reshim"}, fake.Reply{Stderr: "locked", ExitCode: 3})
	if exit := r.npmGlobals(); exit != 0 || !strings.Contains(r.out.String(), "run `mise reshim` by hand: exit 3: locked") {
		t.Errorf("prune = %d, %q", exit, r.out)
	}
}

// oldMac has every retired copy, and some that must stay.
func oldMac() *rig {
	r := newRig(map[string]string{
		"/p/lib/node_modules/pyright/index.js":      "",
		"/p/lib/node_modules/pyright/langserver.js": "",
		"/p/lib/node_modules/leftpad/package.json":  "",
		"/x/uv/tools/mypy/bin/mypy":                 "",
		"/x/uv/tools/marimo/bin/marimo":             "",
	})
	r.files.Link("/fake/bin/pyright", "/p/lib/node_modules/pyright/index.js")
	r.files.Link("/fake/bin/pyright-langserver", "/p/lib/node_modules/pyright/langserver.js")
	r.files.Link("/fake/bin/mypy", "/x/uv/tools/mypy/bin/mypy")
	for _, name := range []string{"pyright", "pyright-langserver", "mypy"} {
		r.commands.Install(name, fake.Reply{})
	}
	r.commands.Install("uv", fake.Reply{Stdout: "/x/uv/tools\r\n"})
	r.commands.Install("brew", fake.Reply{Stdout: "jq\nruff\n"})
	r.commands.Install("mise", fake.Reply{Stdout: `{"ruff":[{"version":"0.12.7","installed":true}]}`})
	r.terminal.Do = func(command []string) int {
		if slices.Equal(command, []string{"uv", "tool", "uninstall", "mypy"}) {
			_ = r.files.Remove("/x/uv/tools/mypy")
		}
		return 0
	}
	return r
}

func TestEveryToolIsAskedForWhatItBrought(t *testing.T) {
	t.Parallel()
	r := oldMac()
	want := []string{
		"uv-tool:mypy", "brew:ruff", "mise-unmanaged:ruff@0.12.7", "path:mypy:/fake/bin/mypy",
		"path:pyright:/fake/bin/pyright", "path:pyright-langserver:/fake/bin/pyright-langserver",
	}
	if got := r.pythonRetired().Sweep(); !slices.Equal(got.Findings, want) || got.Unanswered != nil {
		t.Errorf("sweep = %+v\nwant %q", got, want)
	}
	r.commands.Install("brew", fake.Reply{Stdout: "ruff\n", Stderr: "locked", ExitCode: 1})
	if got := r.pythonRetired().Sweep(); !slices.Equal(got.Unanswered, []string{"brew: exit 1: locked"}) {
		t.Errorf("unanswered = %q", got.Unanswered)
	}
}

func TestAPruneTakesTheRetiredToolsAwayWithWhatBroughtThem(t *testing.T) {
	t.Parallel()
	r := oldMac()
	if exit := r.pythonTools(); exit != 0 {
		t.Errorf("exit = %d, want 0\n%s", exit, r.out)
	}
	want := [][]string{{"uv", "tool", "uninstall", "mypy"}, {"brew", "uninstall", "ruff"}, {"mise", "uninstall", "ruff@0.12.7"}}
	if !slices.EqualFunc(r.terminal.Commands, want, slices.Equal) {
		t.Errorf("commands = %q, want %q", r.terminal.Commands, want)
	}
	r.has(t, "/p/lib/node_modules/pyright", false)
	r.has(t, "/p/lib/node_modules/leftpad", true)
	r.has(t, "/x/uv/tools/marimo", true)
	for _, line := range []string{
		"gone path:mypy:/fake/bin/mypy\n",
		"removed path:pyright-langserver:/fake/bin/pyright-langserver\n",
	} {
		if !strings.Contains(r.out.String(), line) {
			t.Errorf("output = %q, want %q in it", r.out, line)
		}
	}
}

func TestThePyrightOfAProjectStays(t *testing.T) {
	t.Parallel()
	r := newRig(map[string]string{"/proj/node_modules/pyright/index.js": ""})
	r.files.Link("/fake/bin/pyright", "/proj/node_modules/pyright/index.js")
	r.commands.Install("pyright", fake.Reply{})
	r.commands.Install("uv", fake.Reply{Stdout: "/x/uv/tools\n"})
	if exit := r.pythonTools(); exit != 0 || !strings.Contains(r.out.String(), "left path:pyright:/fake/bin/pyright (nothing here knows") {
		t.Errorf("prune = %d, %q", exit, r.out)
	}
	r.has(t, "/proj/node_modules/pyright/index.js", true)
}

func TestAFailedUninstallFailsTheRunAfterTheRestWasTried(t *testing.T) {
	t.Parallel()
	r := oldMac()
	r.terminal.Do = func(command []string) int { return map[string]int{"uv": 2}[command[0]] }
	if exit := r.pythonTools(); exit != 1 {
		t.Errorf("exit = %d, want 1", exit)
	}
	if text := r.out.String(); !strings.Contains(text, "could NOT remove uv-tool:mypy: exit 2") || !strings.Contains(text, "removed brew:ruff") {
		t.Errorf("output = %q", text)
	}
	broken := oldMac()
	broken.terminal.StartErr = errors.New("cannot start")
	if exit := broken.pythonTools(); exit != 1 || !strings.Contains(broken.out.String(), "cannot start") {
		t.Errorf("prune = %d, %q", exit, broken.out)
	}
}

func TestAToolThatDidNotAnswerFailsThePruneToo(t *testing.T) {
	t.Parallel()
	r := newRig(nil)
	r.commands.Install("mise", fake.Reply{Stderr: "bad config", ExitCode: 1})
	if exit := r.pythonTools(); exit != 1 || !strings.Contains(r.out.String(), "not looked at: mise: exit 1: bad config") {
		t.Errorf("prune = %d, %q", exit, r.out)
	}
	noUv := newRig(nil)
	if exit := noUv.pythonTools(); exit != 1 || !strings.Contains(noUv.out.String(), "not looked at: uv: it is not on PATH") {
		t.Errorf("prune without uv = %d, %q", exit, noUv.out)
	}
	clean := newRig(nil)
	clean.commands.Install("uv", fake.Reply{Stdout: "/x/uv/tools\n"})
	if exit := clean.pythonTools(); exit != 0 || clean.out.String() != "no retired Python tool was found\n" {
		t.Errorf("prune = %d, %q", exit, clean.out)
	}
}
