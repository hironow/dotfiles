package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/jev/fake"
	"github.com/hironow/dotfiles/tools/jev/internal/effort"
	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// machine is one test's world: every port is a fake, and the two writers are
// buffers a test can read back.
type machine struct {
	World
	oracle  *fake.Oracle
	files   *fake.Files
	host    *fake.Host
	proxy   *fake.Proxy
	browser *fake.Browser
	clock   *fake.Clock
	out     *bytes.Buffer
	err     *bytes.Buffer
}

const (
	home     = "/home/owner"
	checkout = "/home/owner/dotfiles"
	self     = "/home/owner/dotfiles/output/jev/jev"
)

func newMachine() *machine {
	m := &machine{
		oracle: &fake.Oracle{}, files: fake.NewFiles(), host: fake.NewHost(),
		proxy: fake.NewProxy(), browser: &fake.Browser{}, clock: &fake.Clock{},
		out: &bytes.Buffer{}, err: &bytes.Buffer{},
	}
	m.World = World{
		Oracle: m.oracle, Files: m.files, Host: m.host, Proxy: m.proxy,
		Browser: m.browser, Clock: m.clock,
		Environ:  map[string]string{"JEV_HEADROOM": "off"},
		Home:     home,
		Self:     self,
		Checkout: checkout,
		Platform: "linux",
		Out:      m.out, Err: m.err,
	}
	return m
}

// hard is an answer Jev gives for a task it judges hard.
var hard = effort.Answers{"difficulty": map[string]any{"score": 2.0, "confidence": 0.9}}

func TestLaunchHandsTheHostTheEffortJevPicked(t *testing.T) {
	m := newMachine()
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"
	m.oracle.Answers = hard
	m.host.Install("claude", "/usr/bin/claude")

	if code := m.run([]string{"launch", "claude", "write", "a", "lock"}, strings.NewReader("")); code != 0 {
		t.Fatalf("exit = %d, want 0\n%s", code, m.err)
	}
	if m.host.Replaced == nil {
		t.Fatal("no host was started")
	}
	command := m.host.Replaced.Command
	if command[0] != "/usr/bin/claude" {
		t.Fatalf("command = %v, want the resolved claude", command)
	}
	if !hasPair(command, "--effort", "high") {
		t.Fatalf("command = %v, want --effort high", command)
	}
	if command[len(command)-1] != "write a lock" {
		t.Fatalf("command = %v, want the task last", command)
	}
}

func TestLaunchNeverPutsTheKeyIntoTheHostEnvironment(t *testing.T) {
	m := newMachine()
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"
	m.oracle.Answers = hard
	m.host.Install("claude", "/usr/bin/claude")

	m.run([]string{"launch", "claude", "write", "a", "lock"}, strings.NewReader(""))

	for name, value := range m.host.Replaced.Env {
		if strings.Contains(value, "secret-key") {
			t.Fatalf("%s carries the key into the host", name)
		}
	}
	if len(m.oracle.Keys) != 1 || m.oracle.Keys[0] != "secret-key" {
		t.Fatalf("keys sent to Jev = %v, want the key once", m.oracle.Keys)
	}
}

func TestLaunchGoesOnWithoutAKey(t *testing.T) {
	m := newMachine()
	m.host.Install("claude", "/usr/bin/claude")

	if code := m.run([]string{"launch", "claude", "write", "a", "lock"}, strings.NewReader("")); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if m.host.Replaced == nil {
		t.Fatal("no key stopped the launch")
	}
	if !hasPair(m.host.Replaced.Command, "--effort", "medium") {
		t.Fatalf("command = %v, want medium", m.host.Replaced.Command)
	}
	if len(m.oracle.Asked) != 0 {
		t.Fatal("Jev was asked without a key")
	}
}

func TestLaunchGoesOnWhenTheKeyFilePermissionsCannotBeRead(t *testing.T) {
	m := newMachine()
	path := filepath.Join(home, ".config", "jev", "env")
	m.files.Put(path, "TYPESAFE_API_KEY=secret-key\n")
	m.files.Refuse(path)
	m.host.Install("claude", "/usr/bin/claude")

	if code := m.run([]string{"launch", "claude", "write", "a", "lock"}, strings.NewReader("")); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	if m.host.Replaced == nil {
		t.Fatal("an unreadable key file stopped the launch")
	}
	if !strings.Contains(m.err.String(), "cannot read the permissions") {
		t.Fatalf("stderr = %q, want one line about the permissions", m.err)
	}
	if strings.Contains(m.err.String(), "secret-key") {
		t.Fatal("the key was printed")
	}
}

func TestLaunchRefusesAnEmptyTask(t *testing.T) {
	m := newMachine()
	if code := m.run([]string{"launch", "claude"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if m.host.Replaced != nil {
		t.Fatal("a host was started without a task")
	}
}

func TestTheProxyPortIsRecordedBeforeTheProxyStarts(t *testing.T) {
	m := newMachine()
	m.Environ = map[string]string{}
	m.host.Install("headroom", "/usr/bin/headroom")
	m.proxy.Port = 4321
	m.proxy.StartErr = errors.New("no")

	if port := m.proxyPort(nil); port != 0 {
		t.Fatalf("port = %d, want none", port)
	}
	recorded := m.proxy.Records[filepath.ToSlash(proxy.StatePath(home, m.Environ))]
	if !strings.Contains(string(recorded), "4321") {
		t.Fatalf("record = %q, want the port we were about to start", recorded)
	}
	if !m.proxy.Released {
		t.Fatal("the launch lock was not released")
	}
}

func TestADeadProxyIsStoppedAndTheLaunchGoesOn(t *testing.T) {
	m := newMachine()
	m.Environ = map[string]string{}
	m.host.Install("headroom", "/usr/bin/headroom")
	m.proxy.Running = &fake.Started{Live: false}

	if port := m.proxyPort(nil); port != 0 {
		t.Fatalf("port = %d, want none", port)
	}
	if !m.proxy.Running.Stopped {
		t.Fatal("a proxy that never got ready was left behind")
	}
	if len(m.clock.Slept) != 0 {
		t.Fatalf("waited %v for a process that was gone", m.clock.Slept)
	}
}

func TestAProxyThatIsAlreadyThereIsReused(t *testing.T) {
	m := newMachine()
	m.Environ = map[string]string{}
	m.host.Install("headroom", "/usr/bin/headroom")
	m.proxy.Records[filepath.ToSlash(proxy.StatePath(home, m.Environ))] = proxy.WriteRecord(5555, m.clock.Now())
	m.proxy.Healthy = 5555

	if port := m.proxyPort(nil); port != 5555 {
		t.Fatalf("port = %d, want the recorded 5555", port)
	}
	if m.proxy.Started != nil {
		t.Fatal("a second proxy was started")
	}
}

// The gap the model showed: a launch killed while its proxy was still coming
// up leaves a proxy no later launch would ever look at. With the moment in the
// record, the next launch waits for that very port instead of starting a
// second one (glossary: Spec/proxy_handover.qnt, waits_for_record).
func TestAProxyStillStartingIsWaitedForNotReplaced(t *testing.T) {
	m := newMachine()
	m.Environ = map[string]string{}
	m.host.Install("headroom", "/usr/bin/headroom")
	m.proxy.Records[filepath.ToSlash(proxy.StatePath(home, m.Environ))] =
		proxy.WriteRecord(5555, m.clock.Now())
	m.proxy.Healthy = 5555
	m.proxy.HealthyAfter = 3 // it answers on the fourth probe

	if port := m.proxyPort(nil); port != 5555 {
		t.Fatalf("port = %d, want the recorded 5555", port)
	}
	if m.proxy.Started != nil {
		t.Fatal("a second proxy was started while the first was coming up")
	}
	if len(m.clock.Slept) == 0 {
		t.Fatal("the launch did not wait at all")
	}
	if !strings.Contains(m.err.String(), "still starting") {
		t.Fatalf("stderr = %q, want one line about waiting", m.err.String())
	}
}

// The cost of waiting: when nothing ever comes up, the launch waits out what is
// left of the limit, then clears the dead record and starts its own proxy.
func TestARecordedPortThatNeverComesUpIsClearedThenReplaced(t *testing.T) {
	m := newMachine()
	m.Environ = map[string]string{}
	m.host.Install("headroom", "/usr/bin/headroom")
	state := filepath.ToSlash(proxy.StatePath(home, m.Environ))
	m.proxy.Records[state] = proxy.WriteRecord(5555, m.clock.Now())
	m.proxy.Port = 4321
	m.proxy.Healthy = 4321 // only the proxy we start ourselves answers

	if port := m.proxyPort(nil); port != 4321 {
		t.Fatalf("port = %d, want our own 4321", port)
	}
	if m.proxy.Started == nil {
		t.Fatal("no proxy of our own was started")
	}
	var waited time.Duration
	for _, d := range m.clock.Slept {
		waited += d
	}
	// The limit is inclusive, so the last poll may fall one interval past it.
	if waited > readyWait+readyPoll {
		t.Fatalf("waited %v, longer than the limit %v", waited, readyWait)
	}
	if !strings.Contains(string(m.proxy.Records[state]), "4321") {
		t.Fatalf("record = %q, want the port we started", m.proxy.Records[state])
	}
}

func TestABusyLockMeansNoProxyAndNoWait(t *testing.T) {
	m := newMachine()
	m.Environ = map[string]string{}
	m.host.Install("headroom", "/usr/bin/headroom")
	m.proxy.Busy = true

	if port := m.proxyPort(nil); port != 0 {
		t.Fatalf("port = %d, want none", port)
	}
	if m.proxy.Started != nil {
		t.Fatal("a proxy was started while another launch held the lock")
	}
}

func TestTheHookFailsOpenOnAPayloadItCannotRead(t *testing.T) {
	m := newMachine()
	if code := m.run([]string{"hook", "agent"}, strings.NewReader("{ not json")); code != 0 {
		t.Fatalf("exit = %d, want 0: the hook must never stop a session", code)
	}
}

func TestPiInstallPlacesOurExtensionAndRefusesAPersonsFile(t *testing.T) {
	m := piMachine(t)
	m.files.Put(filepath.Join(checkout, "config/pi/extensions/rtk.ts"), "// dotfiles-managed: rtk\nconst b = 2\n")
	m.files.Put(filepath.Join(home, ".pi/agent/extensions/rtk.ts"), "// mine\n")

	err := m.installPi(filepath.Join(home, ".pi/agent"), false)
	if err == nil || !strings.Contains(err.Error(), "refusing to replace user extension") {
		t.Fatalf("error = %v, want a refusal for the person's file", err)
	}
	// The refusal must not hold back the extension that can be placed.
	placed := filepath.ToSlash(filepath.Join(home, ".pi/agent/extensions/jev-sonnet-fallback.ts"))
	if m.files.Links[placed] == "" {
		t.Fatalf("links = %v, want our extension linked", m.files.Links)
	}
	if m.files.Text[filepath.ToSlash(filepath.Join(home, ".pi/agent/extensions/rtk.ts"))] != "// mine\n" {
		t.Fatal("the person's file was replaced")
	}
}

func TestPiInstallRetiresOurOwnLeftoverOnly(t *testing.T) {
	m := piMachine(t)
	extensions := filepath.Join(home, ".pi/agent/extensions")
	m.files.Put(filepath.Join(extensions, "gone.ts"), piagent.ExtensionMarker+"gone\nbody\n")
	m.files.Put(filepath.Join(extensions, "theirs.ts"), "// someone else\n")

	if err := m.installPi(filepath.Join(home, ".pi/agent"), false); err != nil {
		t.Fatalf("install = %v", err)
	}
	if m.files.IsFile(filepath.Join(extensions, "gone.ts")) {
		t.Fatal("our retired extension was kept")
	}
	if !m.files.IsFile(filepath.Join(extensions, "theirs.ts")) {
		t.Fatal("someone else's extension was removed")
	}
}

func TestPiInstallWritesTheAgentsWithThisProgramsPath(t *testing.T) {
	m := piMachine(t)
	if err := m.installPi(filepath.Join(home, ".pi/agent"), false); err != nil {
		t.Fatalf("install = %v", err)
	}
	written := m.files.Text[filepath.ToSlash(filepath.Join(home, ".pi/agent/agents/codex-jev.md"))]
	if !strings.Contains(written, piagent.YAMLQuoted(self)) {
		t.Fatalf("agent = %q, want this program's own path", written)
	}
	if !strings.Contains(written, piagent.AgentMarker) {
		t.Fatalf("agent = %q, want our marker", written)
	}
}

func TestPiInstallTurnsTelemetryOff(t *testing.T) {
	m := piMachine(t)
	if err := m.installPi(filepath.Join(home, ".pi/agent"), false); err != nil {
		t.Fatalf("install = %v", err)
	}
	settings := m.files.Text[filepath.ToSlash(filepath.Join(home, ".pi/agent/settings.json"))]
	for _, key := range []string{"enableInstallTelemetry", "enableAnalytics"} {
		if !strings.Contains(settings, `"`+key+`": false`) {
			t.Fatalf("settings = %q, want %s off", settings, key)
		}
	}
}

// piMachine is a machine with a checkout that owns one extension and one
// agent, and a Pi that answers every command.
func piMachine(t *testing.T) *machine {
	t.Helper()
	m := newMachine()
	m.host.Install("pi", "/usr/bin/pi")
	m.files.Put(filepath.Join(checkout, "dump/harness/pi-packages.json"), `["npm:pi-blackhole"]`)
	m.files.Put(filepath.Join(checkout, "config/pi/extensions/jev-sonnet-fallback.ts"),
		piagent.ExtensionMarker+"jev-sonnet-fallback\nconst a = 1\n")
	m.files.Put(filepath.Join(checkout, "config/pi/agents/codex-jev.md"),
		"---\ncommand: \"@JEV@\"\nargs: [\"@COMMAND@\"]\n---\n")
	m.files.Dirs[filepath.ToSlash(filepath.Join(home, ".pi/agent/npm/node_modules/pi-blackhole"))] = true
	return m
}

// After a `git pull` that moves the extension, the copy in the Pi home still
// carries our first line but is no longer our source. The launch must hand it
// no key and say so, with the command that puts it right: a silent Jev route
// is the fault this move set out to remove.
func TestAStaleExtensionCopyGetsNoKeyAndOneLineOfWhy(t *testing.T) {
	source := filepath.Join(checkout, "config/pi/extensions/jev-sonnet-fallback.ts")
	destination := filepath.Join(home, ".pi/agent/extensions/jev-sonnet-fallback.ts")
	for name, c := range map[string]struct {
		text string
		says string
	}{
		"our older copy": {piagent.ExtensionMarker + "jev-sonnet-fallback\nold()\n", "not this checkout's source"},
		"someone's file": {"// mine\n", "is not ours"},
	} {
		t.Run(name, func(t *testing.T) {
			m := newMachine()
			m.Environ["TYPESAFE_API_KEY"] = "secret-key"
			m.oracle.Answers = hard
			m.host.Install("pi", "/usr/bin/pi")
			m.host.Says("pi", fake.Result{Stdout: "ready\n"})
			m.files.Put(source, piagent.ExtensionMarker+"jev-sonnet-fallback\nconst a = 1\n")
			m.files.Put(destination, c.text)

			m.run([]string{"launch", "pi", "write", "a", "lock"}, strings.NewReader(""))

			if m.host.Replaced == nil {
				t.Fatal("the launch stopped instead of going on without the key")
			}
			if _, handed := m.host.Replaced.Env["JEV_KEY_HANDOFF"]; handed {
				t.Fatal("the key was handed to an extension that is not our source")
			}
			if !strings.Contains(m.err.String(), c.says) {
				t.Fatalf("stderr = %q, want it to say %q", m.err.String(), c.says)
			}
			if !strings.Contains(m.err.String(), "just pi-extensions-install") {
				t.Fatalf("stderr = %q, want the recovery command", m.err.String())
			}
		})
	}
}

// The one case that does hand the key over: our source, byte for byte.
func TestTheCurrentExtensionCopyGetsTheKey(t *testing.T) {
	m := newMachine()
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"
	m.oracle.Answers = hard
	m.host.Install("pi", "/usr/bin/pi")
	m.host.Says("pi", fake.Result{Stdout: "ready\n"})
	text := piagent.ExtensionMarker + "jev-sonnet-fallback\nconst a = 1\n"
	m.files.Put(filepath.Join(checkout, "config/pi/extensions/jev-sonnet-fallback.ts"), text)
	m.files.Put(filepath.Join(home, ".pi/agent/extensions/jev-sonnet-fallback.ts"), text)

	m.run([]string{"launch", "pi", "write", "a", "lock"}, strings.NewReader(""))

	if m.host.Replaced == nil {
		t.Fatal("the launch did not start Pi")
	}
	if m.host.Replaced.Env["JEV_KEY_HANDOFF"] != "secret-key" {
		t.Fatal("our own source got no key")
	}
}

func TestVerifyRefusesAnUnknownTarget(t *testing.T) {
	m := newMachine()
	if code := m.run([]string{"verify", "nothing"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if code := m.run([]string{"verify", "headroom", "nothing"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
}

func TestEgmRequiredPathsAreAnswered(t *testing.T) {
	m := newMachine()
	if code := m.run([]string{"pi", "egm-required-paths"}, strings.NewReader("")); code != 0 {
		t.Fatalf("exit = %d, want 0", code)
	}
	lines := splitLines(m.out.String())
	if len(lines) != len(piagent.RequiredPaths()) || lines[0] != "LICENSE" {
		t.Fatalf("paths = %v", lines)
	}
}

func TestAnUnknownCommandIsRefused(t *testing.T) {
	m := newMachine()
	if code := m.run([]string{"fly"}, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if code := m.run(nil, strings.NewReader("")); code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
}

func hasPair(words []string, flag, value string) bool {
	for index := 0; index+1 < len(words); index++ {
		if words[index] == flag && words[index+1] == value {
			return true
		}
	}
	return false
}
