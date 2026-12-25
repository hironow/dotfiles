package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"

	"github.com/goccy/go-json/jsontext"
	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/homeplan"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/homeswitch/fake"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/registration"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/releasestore"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

const (
	claudeFile = "/h/.claude/settings.json"
	codexFile  = "/h/.codex/hooks.json"
	advice     = "agent-hook gc: after removing a direct release block, restart sessions that read it before deleting that release"
)

var place = switchjournal.Place{OS: "linux", Binary: "agent-hook", Data: "/d/dotfiles/agent-hooks", State: "/s"}

func release(id string) switchjournal.Release {
	return switchjournal.Release{Path: "/d/dotfiles/agent-hooks/releases/" + id + "/agent-hook", ID: id, SHA256: strings.Repeat(id[:1], 64)}
}

// world is a machine that only this test has: two homes on their scripts.
type world struct {
	machine
	disk     *fake.Disk
	releases *fake.Releases
	shell    *shell
	// between runs before each line after the first.
	between func(line int)
}

type shell struct {
	reason string
	asked  int
}

func (s *shell) Unready() string {
	s.asked++
	return s.reason
}

func newWorld() *world {
	disk := fake.NewDisk()
	disk.Files[claudeFile] = []byte(`{"model":"opus","hooks":` + scriptsOf("claude") + `}`)
	disk.Files[codexFile] = []byte(`{"hooks":` + scriptsOf("codex") + `}`)
	releases := &fake.Releases{
		Disk: disk, At: place, All: map[string]switchjournal.Release{}, Checkout: release("1111111111111111"),
		Broken: map[string]bool{}, Running: map[string]error{},
	}
	w := &world{disk: disk, releases: releases, shell: &shell{}, between: func(int) {}}
	w.machine = machine{releases: releases, disk: disk, shell: w.shell, render: registration.Main}
	return w
}

func scriptsOf(key string) string {
	return `{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"bash \"/h/.` + key + `/hooks/block-commands.sh\"","timeout":30}]}]}`
}

func homeLine(key string) string {
	return fmt.Sprintf(`{"key":%q,"directory":"/h/.%s","harness":%q,"scripts":%s,"third_party":[]}`, key, key, key, scriptsOf(key))
}

func start(operation string, homes ...string) string {
	return fmt.Sprintf(`{"operation":%q,"homes":[%s],"registrations":[%q,%q],"delete":false}`, operation, strings.Join(homes, ","), claudeFile, codexFile)
}

func apply(key string) string { return fmt.Sprintf(`{"apply":%q}`, key) }

// input hands out one line per read, as a caller that waits for each answer.
type input struct {
	w     *world
	lines []string
	next  int
}

func (in *input) Read(p []byte) (int, error) {
	if in.next == len(in.lines) {
		return 0, io.EOF
	}
	if in.next > 0 {
		in.w.between(in.next)
	}
	in.next++
	return copy(p, in.lines[in.next-1]+"\n"), nil
}

// serve runs one session, and returns the first answer and the later ones.
func (w *world) serve(t *testing.T, lines ...string) (answer, []applied) {
	t.Helper()
	var out bytes.Buffer
	if err := w.machine.serve(&input{w: w, lines: lines}, &out); err != nil {
		t.Fatal(err)
	}
	if w.releases.Locked || w.releases.Held {
		t.Error("a lock is still held")
	}
	read := jsontext.NewDecoder(&out)
	var first answer
	if err := json.UnmarshalDecode(read, &first, json.RejectUnknownMembers(true)); err != nil {
		t.Fatal(err)
	}
	var later []applied
	for {
		var one applied
		err := json.UnmarshalDecode(read, &one, json.RejectUnknownMembers(true))
		if errors.Is(err, io.EOF) {
			return first, later
		}
		if err != nil {
			t.Fatal(err)
		}
		later = append(later, one)
	}
}

func actions(a answer) (list []string) {
	for _, home := range a.Homes {
		list = append(list, fmt.Sprintf("%s %s %v", home.Key, home.Action, home.Changed))
	}
	return list
}

func messages(later []applied) (list []string) {
	for _, one := range later {
		list = append(list, one.Message)
	}
	return list
}

func same(t *testing.T, about string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s:\n%s\nwant\n%s", about, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestASyncWiresTheHomesOnce(t *testing.T) {
	w := newWorld()
	first, later := w.serve(t, start("sync", homeLine("claude"), homeLine("codex")), apply("claude"), apply("codex"))
	same(t, "plans", actions(first), "claude register true", "codex register true")
	same(t, "results", messages(later), "agent-hook: claude wired (1111111111111111)", "agent-hook: codex wired (1111111111111111)")
	if first.Stopped != "" || first.Release != "" || !first.Changed || len(first.Messages) != 0 {
		t.Errorf("%+v", first)
	}
	want := applied{"claude", homeplan.Register, switchjournal.Committed, "", "1111111111111111", "agent-hook: claude wired (1111111111111111)"}
	if later[0] != want {
		t.Errorf("%+v, want %+v", later[0], want)
	}
	claude, codex := string(w.disk.Files[claudeFile]), string(w.disk.Files[codexFile])
	for about, holds := range map[string]bool{
		"claude runs the link":         strings.Contains(claude, place.Link("claude")),
		"claude lost its script":       !strings.Contains(claude, "block-commands.sh"),
		"claude keeps its model":       strings.Contains(claude, `"model": "opus"`),
		"codex runs the link, by a sh": strings.Contains(codex, "'"+place.Link("codex")+"' codex pre"),
		"codex keeps its script":       strings.Contains(codex, "block-commands.sh"),
		"the links name the release":   w.disk.Links[place.Link("claude")] == w.releases.Checkout.Path && w.disk.Links[place.Link("codex")] == w.releases.Checkout.Path,
		"no journal is left":           w.disk.Files[place.Journal("claude")] == nil && w.disk.Files[place.Journal("codex")] == nil,
	} {
		if !holds {
			t.Errorf("not so: %s\n%s\n%s\n%v", about, claude, codex, w.disk.Links)
		}
	}

	first, later = w.serve(t, start("sync", homeLine("claude"), homeLine("codex")), apply("claude"), apply("codex"))
	same(t, "plans again", actions(first), "claude nothing false", "codex nothing false")
	same(t, "results again", messages(later), "agent-hook: claude unchanged", "agent-hook: codex unchanged")
	if first.Changed {
		t.Error("the second sync has something to do")
	}
}

func TestANewReleaseMovesTheLinksAlone(t *testing.T) {
	w := newWorld()
	w.serve(t, start("sync", homeLine("claude")), apply("claude"))
	before := string(w.disk.Files[claudeFile])
	w.releases.Checkout = release("2222222222222222")
	first, later := w.serve(t, start("sync", homeLine("claude")), apply("claude"))
	same(t, "plans", actions(first), "claude link true")
	same(t, "results", messages(later), "agent-hook: claude link moved to 2222222222222222")
	if string(w.disk.Files[claudeFile]) != before || w.disk.Links[place.Link("claude")] != w.releases.Checkout.Path {
		t.Errorf("%s, %v", w.disk.Files[claudeFile], w.disk.Links)
	}
}

func TestAPreviewChangesNothing(t *testing.T) {
	w := newWorld()
	w.releases.Busy = errors.New("another run holds the lock")
	before := w.disk.Copy()
	first, later := w.serve(t, start("preview", homeLine("claude"), homeLine("codex")), apply("claude"))
	if first.Release != "unknown: release 1111111111111111 is not built" || first.Stopped != "" || len(w.releases.All) != 0 {
		t.Errorf("%+v, releases %v", first, w.releases.All)
	}
	same(t, "plans with no release", actions(first), "claude scripts false", "codex scripts false")

	w.releases.All[w.releases.Checkout.Path] = w.releases.Checkout
	first, more := w.serve(t, start("preview", homeLine("claude"), homeLine("codex")), apply("claude"))
	same(t, "plans", actions(first), "claude register true", "codex register true")
	if len(later)+len(more) != 0 {
		t.Errorf("it applied: %v %v", later, more)
	}
	if fmt.Sprint(w.disk.Files, w.disk.Links) != fmt.Sprint(before.Files, before.Links) {
		t.Errorf("the disk changed: %v", w.disk)
	}
}

func TestAHomeGoesBackToItsScriptsAndComesAgain(t *testing.T) {
	w := newWorld()
	w.serve(t, start("sync", homeLine("claude"), homeLine("codex")), apply("claude"), apply("codex"))

	first, later := w.serve(t, start("uninstall", homeLine("claude"), homeLine("codex")), apply("claude"), apply("codex"))
	same(t, "uninstall", append(actions(first), messages(later)...),
		"claude unregister true", "codex unregister true", "agent-hook: claude uninstalled", "agent-hook: codex uninstalled")
	if strings.Contains(string(w.disk.Files[claudeFile])+string(w.disk.Files[codexFile]), "agent-hook") {
		t.Errorf("%s\n%s", w.disk.Files[claudeFile], w.disk.Files[codexFile])
	}

	// A sync leaves them there, and an install takes them back.
	first, _ = w.serve(t, start("sync", homeLine("claude"), homeLine("codex")))
	same(t, "sync", actions(first), "claude uninstalled false", "codex uninstalled false")
	_, later = w.serve(t, start("install", homeLine("claude")), apply("claude"))
	same(t, "install", messages(later), "agent-hook: claude wired (1111111111111111)")
	if _, marked := w.disk.Files[place.Mark("claude")]; marked {
		t.Error("the mark is still there")
	}
}

// The first line may ask for Codex's older guards too, and then for all of
// agent-hook's hooks in place of the scripts.
func TestCodexGetsWhatTheFirstLineAsksForBesideTheGuards(t *testing.T) {
	w := newWorld()
	w.serve(t, start("sync", homeLine("codex")), apply("codex"))
	const timeout = `"timeout": 30`
	file := string(w.disk.Files[codexFile])
	last := strings.LastIndex(file, timeout) // the guard of Bash
	w.disk.Files[codexFile] = []byte(file[:last] + `"timeout": 10` + file[last+len(timeout):])

	asking := func(scripts, more string) string {
		return `{"key":"codex","directory":"/h/.codex","harness":"codex","scripts":` + scripts + `,"third_party":[],` + more + `}`
	}
	registered := func(home string) string {
		w.serve(t, start("sync", home), apply("codex"))
		file := string(w.disk.Files[codexFile])
		return fmt.Sprintf("scripts %d, command guards %d, rtk %d", strings.Count(file, "block-commands.sh"), strings.Count(file, "--hook command-guard"), strings.Count(file, "--hook rtk"))
	}
	if got, want := registered(asking(scriptsOf("codex"), `"older_guards":true`)), "scripts 1, command guards 2, rtk 0"; got != want {
		t.Errorf("older guards: %s, want %s", got, want)
	}
	if got, want := registered(asking("{}", `"everything":true`)), "scripts 0, command guards 1, rtk 1"; got != want {
		t.Errorf("everything: %s, want %s", got, want)
	}
}

func TestWithoutAReleaseTheScriptsStay(t *testing.T) {
	w := newWorld()
	w.releases.NoBuild = errors.New("no Go")
	first, later := w.serve(t, start("sync", homeLine("claude"), homeLine("codex")), apply("claude"), apply("codex"))
	if first.Release != "no Go" || first.Stopped != "" {
		t.Errorf("%+v", first)
	}
	same(t, "results", messages(later), "agent-hook: claude scripts: no Go", "agent-hook: codex scripts: no Go")

	first, later = w.serve(t, start("install", homeLine("claude")), apply("claude"))
	if first.Stopped != "no release: no Go" || len(first.Homes)+len(later) != 0 {
		t.Errorf("install: %+v, %v", first, later)
	}
}

func TestARenderThatFailsIsNoRelease(t *testing.T) {
	w := newWorld()
	w.render = func(_ []string, _, stderr io.Writer) int {
		_, _ = fmt.Fprintln(stderr, "no such harness")
		return 64
	}
	_, later := w.serve(t, start("sync", homeLine("claude")), apply("claude"))
	same(t, "results", messages(later), "agent-hook: claude scripts: render: exit status 64: no such harness")
}

func TestCodexKeepsItsScriptsUntilItsShellRunsAgentHook(t *testing.T) {
	w := newWorld()
	w.shell.reason = "session: no PowerShell found"
	_, later := w.serve(t, start("sync", homeLine("claude"), homeLine("codex")), apply("claude"), apply("codex"))
	same(t, "results", messages(later), "agent-hook: claude wired (1111111111111111)", "agent-hook: codex scripts: session: no PowerShell found")
	if w.shell.asked != 1 {
		t.Errorf("the shell was asked %d times", w.shell.asked)
	}
}

// A person answers questions between the plan and the change.
func TestAHomeIsPlannedAgainWhenItIsApplied(t *testing.T) {
	w := newWorld()
	w.between = func(line int) {
		if line == 1 {
			w.disk.Files[claudeFile] = []byte(`{"model":"haiku","hooks":{"Stop":[{"hooks":[{"type":"command","command":"mine"}]}]}}`)
		} else {
			w.disk.Files[codexFile] = []byte(`{`)
		}
	}
	first, later := w.serve(t, start("sync", homeLine("claude"), homeLine("codex")), apply("claude"), apply("codex"))
	same(t, "plans", actions(first), "claude register true", "codex register true")
	if later[0].Status != switchjournal.Committed || later[1].Status != switchjournal.Stopped || !strings.HasPrefix(later[1].Reason, "cannot read the home's state: "+codexFile) {
		t.Errorf("%+v", later)
	}
	claude := string(w.disk.Files[claudeFile])
	if !strings.Contains(claude, "haiku") || !strings.Contains(claude, "mine") || !strings.Contains(claude, place.Link("claude")) {
		t.Errorf("the edit is lost: %s", claude)
	}
}

func TestAHomeThatStopsStopsAlone(t *testing.T) {
	w := newWorld()
	w.disk.Files[claudeFile] = []byte("[]")
	first, later := w.serve(t, start("sync", homeLine("claude"), homeLine("codex")), apply("claude"), apply("codex"), apply("work-a"))
	same(t, "plans", actions(first), "claude stop true", "codex register true")
	same(t, "results", messages(later),
		"agent-hook: claude stopped: cannot read the home's state: "+claudeFile+": must be a JSON object",
		"agent-hook: codex wired (1111111111111111)",
		"agent-hook: work-a stopped: this run was not asked about it")

	// The disk does not even let it look.
	w = newWorld()
	w.disk.Faults = []fake.Fault{{At: 2}} // after the names of the journals
	first, _ = w.serve(t, start("sync", homeLine("claude"), homeLine("codex")))
	same(t, "plans", actions(first), "claude stop true", "codex register true")
}

func TestARunFinishesWhatAnEarlierOneLeft(t *testing.T) {
	calm := newWorld()
	calm.serve(t, start("sync", homeLine("claude")), apply("claude"))
	for off := 10; off < calm.disk.Done; off += 5 {
		w := newWorld()
		w.disk.Faults = []fake.Fault{{At: off, Off: true}}
		w.serve(t, start("sync", homeLine("claude")), apply("claude"))
		_, pending := w.disk.Files[place.Journal("claude")]
		w.disk.Restart()
		first, later := w.serve(t, start("sync", homeLine("claude")), apply("claude"))
		if pending != (len(first.Messages) == 1) || pending && (!strings.HasPrefix(first.Messages[0], "agent-hook: claude recovered: ") || !first.Changed) {
			t.Errorf("off at %d, journal %v: %+v", off, pending, first)
		}
		if later[0].Status != switchjournal.Committed || !strings.Contains(string(w.disk.Files[claudeFile]), place.Link("claude")) {
			t.Errorf("off at %d: %+v", off, later)
		}
	}
}

func TestWhatEndsARunBeforeItsHomes(t *testing.T) {
	for name, c := range map[string]struct {
		line  string
		world func(*world)
		want  string
	}{
		"another run":    {start("sync", homeLine("claude")), func(w *world) { w.releases.Busy = errors.New("held by 42") }, "held by 42"},
		"no operation":   {start("switch", homeLine("claude")), func(*world) {}, "unknown operation: switch"},
		"a bad fragment": {`{"operation":"sync","homes":[{"key":"claude","scripts":[]}]}`, func(*world) {}, "claude: scripts: hooks must be an object"},
		"a journal that does not read": {start("sync", homeLine("claude")), func(w *world) {
			w.disk.Files[place.Journal("codex")] = []byte("[]")
		}, "recovery stopped in codex: /s/switch-codex.json: "},
		"journals that cannot be listed": {start("sync", homeLine("claude")), func(w *world) {
			w.disk.Faults = []fake.Fault{{At: 1}}
		}, fake.ErrFault.Error()},
	} {
		w := newWorld()
		c.world(w)
		first, later := w.serve(t, c.line, apply("claude"))
		if !strings.HasPrefix(first.Stopped, c.want) || len(later) != 0 {
			t.Errorf("%s: %+v, %v", name, first, later)
		}
		if strings.Contains(string(w.disk.Files[claudeFile]), "agent-hook") {
			t.Errorf("%s: a home changed", name)
		}
	}
}

func TestALineThatIsNoRequest(t *testing.T) {
	for name, lines := range map[string][]string{
		"nothing":               {},
		"no JSON":               {"sync"},
		"an unknown member":     {`{"operation":"sync","force":true}`},
		"no JSON, later":        {start("sync", homeLine("claude")), "claude"},
		"another member, later": {start("sync", homeLine("claude")), `{"undo":"claude"}`},
	} {
		w := newWorld()
		if err := w.machine.serve(&input{w: w, lines: lines}, io.Discard); err == nil {
			t.Errorf("%s: no error", name)
		}
		if w.releases.Locked {
			t.Errorf("%s: the lock is still held", name)
		}
	}
	w := newWorld()
	if err := w.machine.serve(&input{w: w, lines: []string{start("sync")}}, broken{}); err == nil {
		t.Error("an answer that nobody got: no error")
	}
}

type broken struct{}

func (broken) Write([]byte) (int, error) { return 0, errors.New("closed") }

func TestGCDeletesWhatNothingNames(t *testing.T) {
	ids := []string{"1111111111111111", "2222222222222222", "3333333333333333", "4444444444444444"}
	setup := func() *world {
		w := newWorld()
		for _, id := range ids {
			w.releases.All[release(id).Path] = release(id)
		}
		w.disk.Links[place.Link("claude")] = release(ids[0]).Path
		w.disk.Files[codexFile] = []byte(`{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"$HOME/r/222222222222222\u0032/agent-hook"}]}]}}`)
		w.releases.Running[ids[3]] = fmt.Errorf("%w: access denied", releasestore.ErrRunning)
		return w
	}
	left := func(w *world) (all []string) {
		all, unhold, _ := w.releases.Hold()
		unhold()
		return all
	}

	w := setup()
	first, later := w.serve(t, start("gc"), apply("claude"))
	same(t, "listed", first.Messages, advice,
		"agent-hook gc: unreferenced /d/dotfiles/agent-hooks/releases/"+ids[2],
		"agent-hook gc: unreferenced /d/dotfiles/agent-hooks/releases/"+ids[3])
	same(t, "left", left(w), ids...)
	if first.Stopped != "" || len(later) != 0 {
		t.Errorf("%+v, %v", first, later)
	}

	w = setup()
	remove := strings.Replace(start("gc"), `"delete":false`, `"delete":true`, 1)
	first, _ = w.serve(t, remove)
	same(t, "deleted", first.Messages, advice,
		"agent-hook gc: unreferenced /d/dotfiles/agent-hooks/releases/"+ids[2],
		"agent-hook gc: deleted "+ids[2],
		"agent-hook gc: unreferenced /d/dotfiles/agent-hooks/releases/"+ids[3],
		"agent-hook gc: kept "+ids[3]+"; a program is running it: access denied")
	same(t, "left", left(w), ids[0], ids[1], ids[3])

	w = setup()
	w.releases.Running[ids[2]] = errors.New("the disk is gone")
	first, _ = w.serve(t, remove)
	if first.Stopped != "the disk is gone" || len(first.Messages) != 2 {
		t.Errorf("%+v", first)
	}
	// A registration that cannot be read may name any of them.
	for at := 2; at <= 7; at++ {
		w = setup()
		w.disk.Faults = []fake.Fault{{At: at}}
		first, _ = w.serve(t, remove)
		if first.Stopped != fake.ErrFault.Error() && at <= 5 {
			t.Errorf("operation %d: %+v", at, first)
		}
		if at <= 3 {
			same(t, "left", left(w), ids...)
		}
	}
}

func TestTheCommandLine(t *testing.T) {
	var out, problem bytes.Buffer
	if code := run([]string{"hooks"}, strings.NewReader(""), &out, &problem); code != 64 || out.Len() != 0 || problem.String() != usage+"\n" {
		t.Errorf("exit %d, %q, %q", code, out.String(), problem.String())
	}
	if code := run([]string{"hooks", "session"}, strings.NewReader("no JSON"), &out, &problem); code != 1 || out.Len() != 0 || !strings.Contains(problem.String(), "homesync: the first line: ") {
		t.Errorf("exit %d, %q, %q", code, out.String(), problem.String())
	}
}
