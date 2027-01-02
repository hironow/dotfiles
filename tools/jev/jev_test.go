package main

import (
	"bytes"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/jev/fake"
	"github.com/hironow/dotfiles/tools/jev/internal/effort"
	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
	"github.com/hironow/dotfiles/tools/jev/internal/verdict"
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
		Environ:  map[string]string{},
		Home:     home,
		Self:     self,
		Checkout: checkout,
		Platform: "linux",
		Out:      m.out, Err: m.err,
	}
	return m
}

// recordKey is where the fake keeps the proxy record.
func (m *machine) recordKey() string {
	return filepath.ToSlash(m.proxyFile(proxy.RecordFile))
}

// recorded is the port the proxy record names now.
func (m *machine) recorded() int {
	return proxy.ReadRecord(m.proxy.Records[m.recordKey()]).Port
}

// withHeadroom is a machine that has headroom and a launch that asks for it.
func withHeadroom() *machine {
	m := newMachine()
	m.Environ = map[string]string{"JEV_HEADROOM": "on"}
	m.host.Install("headroom", "/usr/bin/headroom")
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

// Pi's Codex workers read the switch from the environment they inherit, so a
// launch that loses it would send them direct without a word.
func TestLaunchHandsTheHeadroomSwitchToPi(t *testing.T) {
	m := piMachine(t)
	m.Environ["JEV_HEADROOM"] = "on"
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"
	m.oracle.Answers = hard
	m.host.Install("pi", "/usr/bin/pi")
	m.host.Says("pi", fake.Result{Stdout: "ready\n"})

	m.run([]string{"launch", "pi", "write", "a", "lock"}, strings.NewReader(""))

	if m.host.Replaced == nil {
		t.Fatalf("pi was not launched\n%s", m.err)
	}
	if got := m.host.Replaced.Env["JEV_HEADROOM"]; got != "on" {
		t.Fatalf("JEV_HEADROOM = %q for pi, want on", got)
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
	m := withHeadroom()
	m.proxy.Port, m.proxy.Healthy = 4321, 4321

	if port := m.proxyPort(func(int) {}); port != 4321 {
		t.Fatalf("port = %d, want the proxy we started", port)
	}
	if atStart := m.proxy.RecordAtStart[m.recordKey()]; !strings.Contains(atStart, "4321") {
		t.Fatalf("record at the start = %q, want the port we were about to start", atStart)
	}
	if !m.proxy.Released {
		t.Fatal("the launch lock was not released")
	}
}

// A record of a proxy that is not there would make the next launch wait for it
// with the lock in its hand.
func TestAProxyThatDidNotComeUpLeavesNoRecord(t *testing.T) {
	for name, c := range map[string]func(*fake.Proxy){
		"it did not start":       func(p *fake.Proxy) { p.StartErr = errors.New("no") },
		"it died while starting": func(p *fake.Proxy) { p.Running = &fake.Started{Live: false} },
		"it never answered":      func(*fake.Proxy) {},
	} {
		t.Run(name, func(t *testing.T) {
			m := withHeadroom()
			c(m.proxy)
			if port := m.proxyPort(func(int) {}); port != 0 {
				t.Fatalf("port = %d, want none", port)
			}
			if port := m.recorded(); port != 0 {
				t.Fatalf("the record still names port %d", port)
			}
			if !m.proxy.Released {
				t.Fatal("the launch lock was not released")
			}
			// So the next launch starts its own at once.
			m.clock.Slept = nil
			m.proxy.StartErr = errors.New("no")
			m.proxyPort(func(int) {})
			if len(m.clock.Slept) != 0 {
				t.Fatalf("the next launch waited %v for a proxy that is gone", m.clock.Slept)
			}
		})
	}
}

func TestARecordThatCannotBeClearedIsReported(t *testing.T) {
	m := withHeadroom()
	m.forgetProxy()
	if m.err.Len() != 0 {
		t.Fatalf("stderr = %q, want nothing to say", m.err)
	}
	m.proxy.WriteErr = errors.New("the disk is full")
	m.forgetProxy()
	if !strings.Contains(m.err.String(), "the disk is full") {
		t.Fatalf("stderr = %q, want why the record stayed", m.err)
	}
}

func TestAProxyThatCannotBeRecordedIsNotStarted(t *testing.T) {
	m := withHeadroom()
	m.proxy.WriteErr = errors.New("the disk is full")
	if port := m.proxyPort(func(int) {}); port != 0 {
		t.Fatalf("port = %d, want none", port)
	}
	if m.proxy.Started != nil {
		t.Fatal("a proxy nobody could ever find was started")
	}
}

// Several workers that start together all use the proxy that is ready. Only
// starting one needs the lock.
func TestAReadyProxyIsUsedWhileAnotherLaunchHoldsTheLock(t *testing.T) {
	m := withHeadroom()
	m.proxy.Busy = true
	m.proxy.Records[m.recordKey()] = proxy.WriteRecord(5555, m.clock.Now())
	m.proxy.Healthy = 5555

	if port := m.proxyPort(func(int) {}); port != 5555 {
		t.Fatalf("port = %d, want the ready 5555", port)
	}
	if m.err.Len() != 0 {
		t.Fatalf("stderr = %q, want nothing to say", m.err)
	}
}

// The launch that held the lock readied a proxy just before it let go.
func TestTheRecordIsLookedAtAgainOnceTheLockIsHeld(t *testing.T) {
	m := withHeadroom()
	m.proxy.OnLock = func() {
		m.proxy.Records[m.recordKey()] = proxy.WriteRecord(5555, m.clock.Now())
		m.proxy.Healthy = 5555
	}
	if port := m.proxyPort(func(int) {}); port != 5555 {
		t.Fatalf("port = %d, want the 5555 the other launch readied", port)
	}
	if m.proxy.Started != nil {
		t.Fatal("a second proxy was started")
	}
	if !m.proxy.Released {
		t.Fatal("the launch lock was not released")
	}
}

// Another launch may have found the port in the record and be using it already,
// so a proxy that answers at the very last look is kept (glossary:
// Spec/proxy_handover.qnt, givesUp).
func TestAProxyThatAnswersAsItsTimeRunsOutIsKept(t *testing.T) {
	m := withHeadroom()
	m.proxy.Port, m.proxy.Healthy = 4321, 4321
	// One look every half second.
	m.proxy.HealthyAfter = int(readyWait / readyPoll)

	if port := m.proxyPort(func(int) {}); port != 4321 {
		t.Fatalf("port = %d, want the proxy that just made it", port)
	}
	if m.proxy.Running.Stopped || !m.proxy.Running.Let {
		t.Fatal("a proxy that answers was stopped")
	}
}

// Some systems let a connection to port 0 hang until it times out.
func TestARecordWithoutAPortIsNotAskedForAProxy(t *testing.T) {
	m := withHeadroom()
	m.proxy.Port, m.proxy.Healthy = 4321, 4321
	if port := m.proxyPort(func(int) {}); port != 4321 {
		t.Fatalf("port = %d, want the proxy it started", port)
	}
	if want := []int{4321}; !slices.Equal(m.proxy.Asked, want) {
		t.Errorf("asked the ports %v, want %v", m.proxy.Asked, want)
	}
}

func TestADeadProxyIsStoppedAndTheLaunchGoesOn(t *testing.T) {
	m := newMachine()
	m.Environ = map[string]string{"JEV_HEADROOM": "on"}
	m.host.Install("headroom", "/usr/bin/headroom")
	m.proxy.Running = &fake.Started{Live: false}

	if port := m.proxyPort(func(int) {}); port != 0 {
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
	m.Environ = map[string]string{"JEV_HEADROOM": "on"}
	m.host.Install("headroom", "/usr/bin/headroom")
	m.proxy.Records[m.recordKey()] = proxy.WriteRecord(5555, m.clock.Now())
	m.proxy.Healthy = 5555

	if port := m.proxyPort(func(int) {}); port != 5555 {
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
	m.Environ = map[string]string{"JEV_HEADROOM": "on"}
	m.host.Install("headroom", "/usr/bin/headroom")
	m.proxy.Records[m.recordKey()] = proxy.WriteRecord(5555, m.clock.Now())
	m.proxy.Healthy = 5555
	m.proxy.HealthyAfter = 3 // it answers on the fourth probe

	if port := m.proxyPort(func(int) {}); port != 5555 {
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
// left of the limit, then starts its own proxy.
func TestARecordedPortThatNeverComesUpIsReplaced(t *testing.T) {
	m := newMachine()
	m.Environ = map[string]string{"JEV_HEADROOM": "on"}
	m.host.Install("headroom", "/usr/bin/headroom")
	state := m.recordKey()
	m.proxy.Records[state] = proxy.WriteRecord(5555, m.clock.Now())
	m.proxy.Port = 4321
	m.proxy.Healthy = 4321 // only the proxy we start ourselves answers

	if port := m.proxyPort(func(int) {}); port != 4321 {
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

// headroom is installed and its proxy is ready, but this launch did not ask for
// it (ADR-0108): nothing is started, and the ready one is not used either.
func TestALaunchThatDoesNotAskGoesDirect(t *testing.T) {
	for name, record := range map[string][]byte{
		"no proxy":      nil,
		"a ready proxy": proxy.WriteRecord(5555, time.Time{}),
	} {
		t.Run(name, func(t *testing.T) {
			m := withHeadroom()
			delete(m.Environ, "JEV_HEADROOM")
			m.proxy.Records[m.recordKey()] = record
			m.proxy.Healthy = 5555

			if port := m.proxyPort(func(int) {}); port != 0 {
				t.Fatalf("port = %d, want none", port)
			}
			if m.proxy.Started != nil {
				t.Fatal("a proxy was started for a launch that did not ask")
			}
		})
	}
}

func TestABusyLockMeansNoProxyAndNoWait(t *testing.T) {
	m := newMachine()
	m.Environ = map[string]string{"JEV_HEADROOM": "on"}
	m.host.Install("headroom", "/usr/bin/headroom")
	m.proxy.Busy = true

	if port := m.proxyPort(func(int) {}); port != 0 {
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

func TestFreshPiHomeDoesNotInstallPiGoalX(t *testing.T) {
	m := newMachine()
	m.Files = files{}
	m.Checkout = filepath.Join("..", "..")
	install, err := m.readPiInstall(t.TempDir(), false)
	if err != nil {
		t.Fatal(err)
	}
	steps := piagent.InstallSteps(install.plan, install.bundleThere)
	if len(steps) == 0 {
		t.Fatal("no Pi packages planned for a fresh home")
	}
	for _, step := range steps {
		if step[0] == "install" && piagent.NpmName(step[1]) == "pi-goal-x" {
			t.Fatalf("a fresh home would run pi %v", step)
		}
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

// Where links cannot be made, the copy of ours made from a CRLF checkout, or
// left by the Python installer, ends its lines with CRLF. It is still ours,
// so the next install replaces it with the source.
func TestPiInstallRefreshesACopyOfOursWithCRLF(t *testing.T) {
	m := piMachine(t)
	m.Platform = "windows"
	destination := filepath.Join(home, ".pi/agent/extensions/jev-sonnet-fallback.ts")
	m.files.Put(destination, piagent.ExtensionMarker+"jev-sonnet-fallback\r\nconst a = 0\r\n")

	if err := m.installPi(filepath.Join(home, ".pi/agent"), false); err != nil {
		t.Fatalf("install = %v", err)
	}
	if got := m.files.Text[filepath.ToSlash(destination)]; got != piagent.ExtensionMarker+"jev-sonnet-fallback\nconst a = 1\n" {
		t.Fatalf("extension = %q, want the source", got)
	}
}

// The Python installer wrote the EGM guide with CRLF on Windows. The guide is
// still ours: it is replaced, and the install does not stop at it.
func TestTheEGMGuideWrittenWithCRLFIsReplaced(t *testing.T) {
	m := newMachine()
	agentDir := filepath.Join(home, ".pi/agent")
	guide := filepath.Join(agentDir, "docs/agents/egm.md")
	m.files.Put(filepath.Join(checkout, "ROOT_AGENTS_docs_agents_egm.md"), "# EGM\nnew\n")
	m.files.Put(guide, "<!-- dotfiles-managed: egm-guide -->\r\n# EGM\r\nold\r\n")

	if err := m.placeEGMGuide(agentDir); err != nil {
		t.Fatalf("placeEGMGuide = %v", err)
	}
	if got := m.files.Text[filepath.ToSlash(guide)]; got != piagent.EGMGuideMarker+"# EGM\nnew\n" {
		t.Fatalf("guide = %q, want our marker and the source", got)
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

// Claude Code has no Pi extension. A machine without Pi must not hear about one
// at every launch.
func TestAClaudeLaunchSaysNothingAboutPi(t *testing.T) {
	m := newMachine()
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"
	m.oracle.Answers = hard
	m.host.Install("claude", "/usr/bin/claude")

	m.run([]string{"launch", "claude", "write", "a", "lock"}, strings.NewReader(""))

	if strings.Contains(m.err.String(), "Pi") {
		t.Fatalf("stderr = %q, want nothing about Pi", m.err)
	}
}

// A jev built in a worktree finds the link that the main checkout placed. The
// link is right, so nobody must be told to move it.
func TestTheLinkOfAnotherCheckoutIsLeftAlone(t *testing.T) {
	m := newMachine()
	m.Environ["TYPESAFE_API_KEY"] = "secret-key"
	m.oracle.Answers = hard
	m.host.Install("pi", "/usr/bin/pi")
	m.host.Says("pi", fake.Result{Stdout: "ready\n"})
	m.files.Put(filepath.Join(checkout, piagent.ExtensionSource), "source")
	if err := m.files.Link("/home/owner/elsewhere/"+piagent.ExtensionSource,
		filepath.Join(home, ".pi/agent/extensions/jev-sonnet-fallback.ts")); err != nil {
		t.Fatal(err)
	}

	m.run([]string{"launch", "pi", "write", "a", "lock"}, strings.NewReader(""))

	if _, handed := m.host.Replaced.Env["JEV_KEY_HANDOFF"]; handed {
		t.Fatal("the key was handed to an extension that is not our source")
	}
	if !strings.Contains(m.err.String(), "another checkout (/home/owner/elsewhere/") ||
		strings.Contains(m.err.String(), "Move it aside") {
		t.Fatalf("stderr = %q, want where the link leads and no word about moving it", m.err)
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
	lines := verdict.SplitLines(m.out.String())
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
