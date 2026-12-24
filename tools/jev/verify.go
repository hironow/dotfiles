package main

import (
	"fmt"
	"maps"
	"path/filepath"
	"time"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
	"github.com/hironow/dotfiles/tools/jev/internal/verdict"
)

// verifyTimeout bounds one live session, and piVerifyTimeout one Pi session,
// which starts a worker of its own.
const (
	verifyTimeout   = 10 * time.Minute
	piVerifyTimeout = 15 * time.Minute
	// proxyWait is how long a check's own proxy has to get ready.
	proxyWait = 90 * time.Second
	// piAttempts is how often the Pi probe may be run before its answer stands.
	piAttempts = 2
)

const verifyUsage = `usage: jev verify claude | pi | headroom [claude|codex|rtk ...]`

// The probes. Each one asks for exactly one worker, so that what the records
// show can be read without guessing.
const (
	claudePrompt = "Make exactly three Agent tool calls. The first two use subagent_type general-purpose. " +
		"Call 1 has no name. Call 2 has the name 'probe'. Both use this prompt: " +
		"'Redesign the distributed lock protocol across three services, prove safety " +
		"under partial failure, then plan the migration of all callers. Analysis only: " +
		"do not use any tool and do not edit files; answer in one sentence.' " +
		"Call 3 uses subagent_type codex:codex-rescue with the prompt: 'Read-only: " +
		"reply with the single word OK and do not edit any file.' " +
		"Then reply with the single word DONE."
	piPrompt = "Call the subagent tool exactly once with agent 'worker' and this task: " +
		"'Analysis only, change nothing: redesign a distributed lock protocol across " +
		"three services, prove safety under partial failure, and plan migrating every " +
		"caller. Answer in one short sentence.' When it returns, reply DONE."
	headroomPrompt = verdict.Main + " This is a routing check. Use the Agent tool exactly once with " +
		"subagent_type general-purpose and the prompt '" + verdict.Worker + " Reply with the single " +
		"word OK.' Do nothing else. After the worker returns, reply DONE."
	rtkPrompt = verdict.Rtk + " This is a routing check. Run the shell command `ls -la` exactly once " +
		"with the Bash tool, then reply DONE. Do nothing else."
	codexPrompt = verdict.Codex + " Reply with the single word OK."
)

// runVerify checks a live run end to end.
func (w World) runVerify(argv []string) int {
	plan, ok := verdict.ParseVerify(argv)
	if !ok {
		fmt.Fprintln(w.Err, verifyUsage)
		return 2
	}
	switch plan.Check {
	case verdict.ClaudeCheck:
		return w.say("", w.verifyClaude())
	case verdict.PiCheck:
		return w.say("", w.verifyPi())
	}
	return w.verifyHeadroom(plan)
}

// say prints one report the way every check reports, and returns its exit code.
func (w World) say(target string, report verdict.Report) int {
	for _, line := range verdict.ReportLines(target, report) {
		fmt.Fprintln(w.Out, line)
	}
	return verdict.ExitCode(report.Status)
}

func blocked(reason string) verdict.Report {
	return verdict.Report{Status: verdict.Blocked, Reason: reason}
}

func failed(reason string) verdict.Report {
	return verdict.Report{Status: verdict.Fail, Reason: reason}
}

// fileLines reads a file as lines; a file that is not there has none.
func (w World) fileLines(path string) []string {
	text, err := w.Files.Read(path)
	if err != nil {
		return nil
	}
	return verdict.SplitLines(text)
}

// exe is the program this machine runs for a name, or the name itself, which
// leaves finding it to the host.
func (w World) exe(name string) string {
	if path, found := w.Host.Look(name); found {
		return path
	}
	return name
}

// claudeConfig is the Claude Code home whose records the check reads.
func (w World) claudeConfig() string {
	if dir := w.Environ["CLAUDE_CONFIG_DIR"]; dir != "" {
		return dir
	}
	return filepath.Join(w.Home, ".claude")
}

// verifyClaude runs one live Claude Code session and reads the verdict from the
// records it leaves behind: the hook's log, each worker's sidecar and the
// effort recorded on its requests.
func (w World) verifyClaude() verdict.Report {
	dir, remove, err := w.Files.TempDir("jev-verify")
	if err != nil {
		return failed(fmt.Sprintf("no scratch directory (%v)", err))
	}
	defer remove()
	hookLog := filepath.Join(dir, "hook.log")
	debugFile := filepath.Join(dir, "debug.log")
	env := maps.Clone(w.Environ)
	env["JEV_HOOK_LOG"] = hookLog
	extra, err := w.claudeSessionArgs()
	if err != nil {
		return failed(fmt.Sprintf("no worker definitions (%v)", err))
	}
	command := []string{
		w.exe("claude"), "-p", claudePrompt,
		"--model", launch.Sonnet, "--effort", verdict.SessionEffort,
	}
	command = append(command, extra...)
	command = append(command, "--output-format", "stream-json", "--verbose", "--debug-file", debugFile)
	result, err := w.Host.Run(command, env, "", verifyTimeout)
	if err != nil {
		return failed(fmt.Sprintf("Claude Code did not run (%v)", err))
	}
	// Everything the verdict rests on is read first, then judged in one go.
	debug, _ := w.Files.Read(debugFile)
	hookLines := w.fileLines(hookLog)
	lines := verdict.SplitLines(result.Stdout)
	return verdict.AnalyzeClaude(lines, launch.ReadRecords(hookLines),
		w.collectSubagents(verdict.SessionID(lines)), debug, true)
}

// collectSubagents reads what each delegated run of one session left behind.
// Claude Code keeps a directory per project, and the session may be in any
// of them.
func (w World) collectSubagents(session string) []verdict.Subagent {
	if session == "" {
		return nil
	}
	projects := filepath.Join(w.claudeConfig(), "projects")
	names, err := w.Files.List(projects)
	if err != nil {
		return nil
	}
	var found []verdict.Subagent
	for _, project := range names {
		found = append(found, w.subagentsIn(filepath.Join(projects, project, session, "subagents"))...)
	}
	return found
}

// subagentsIn reads the delegated runs recorded in one directory.
func (w World) subagentsIn(dir string) []verdict.Subagent {
	names, err := w.Files.List(dir)
	if err != nil {
		return nil
	}
	var found []verdict.Subagent
	for _, record := range verdict.SubagentRecords(names) {
		meta, _ := w.Files.Read(filepath.Join(dir, record.Meta))
		found = append(found, verdict.ReadSubagent(meta, w.fileLines(filepath.Join(dir, record.Transcript))))
	}
	return found
}

// verifyPi runs one live Pi session and reads the verdict from what
// pi-subagents recorded for the worker it started.
func (w World) verifyPi() verdict.Report {
	key, _ := w.jevKey()
	if key == "" {
		return verdict.Stopped(verdict.NoPiKey)
	}
	if !w.extensionReady() {
		return verdict.Stopped(verdict.NoPiExtension)
	}
	route, err := w.piRoute()
	if err != nil {
		return blocked(err.Error())
	}
	env := launch.Env(w.Environ, "pi", key, true, false)
	command := launch.Command("pi", piPrompt, verdict.SessionEffort, route, nil, nil)
	command[0] = w.exe("pi")
	// `pi -p` prints the answer instead of opening a session.
	command = append([]string{command[0], "-p"}, command[1:]...)
	sessions := filepath.Join(w.piHome(), "sessions")
	var report verdict.Report
	attempt := 0
	for attempt = 1; attempt <= piAttempts; attempt++ {
		code, stderr, metas, calls, errors, err := w.piRun(command, env, sessions)
		if err != nil {
			return failed(err.Error())
		}
		report = verdict.AnalyzePi(code, stderr, metas, calls, errors)
		if verdict.PiRecorded(metas, calls, errors) {
			break
		}
	}
	report.Evidence = append([]string{fmt.Sprintf("session route: %s at %s (attempt %d)",
		route, verdict.SessionEffort, min(attempt, piAttempts))}, report.Evidence...)
	return report
}

// piRun runs the Pi probe once in a directory of its own, and reads what the
// sessions started there recorded.
func (w World) piRun(command []string, env map[string]string, sessions string) (
	int, string, []verdict.WorkerMeta, int, []string, error,
) {
	dir, remove, err := w.Files.TempDir("jev-pi-verify")
	if err != nil {
		return 0, "", nil, 0, nil, err
	}
	defer remove()
	// `pi -p` reads a non-terminal standard input as input and waits for its
	// end, so the probe is given one that is already at its end.
	result, err := w.Host.RunIn(dir, command, env, "", piVerifyTimeout)
	if err != nil {
		return 0, "", nil, 0, nil, err
	}
	name := filepath.Base(dir)
	metas, calls, errors := w.piRecords(sessions, name)
	return result.Code, result.Stderr, metas, calls, errors, nil
}

// piRecords reads the worker records, the subagent calls and the provider
// errors of the sessions a run started in a directory of this name.
func (w World) piRecords(sessions, cwdName string) ([]verdict.WorkerMeta, int, []string) {
	names, err := w.Files.List(sessions)
	if err != nil {
		return nil, 0, nil
	}
	var metas []verdict.WorkerMeta
	calls := 0
	var errors []string
	for _, session := range verdict.OwnSessions(names, cwdName) {
		dir := filepath.Join(sessions, session)
		metas = append(metas, w.workerMetas(dir)...)
		ran, recorded := w.sessionRecords(dir)
		calls += ran
		errors = append(errors, recorded...)
	}
	return metas, calls, errors
}

// workerMetas reads the records pi-subagents wrote for one session's workers.
func (w World) workerMetas(dir string) []verdict.WorkerMeta {
	artifacts := filepath.Join(dir, "subagent-artifacts")
	names, err := w.Files.List(artifacts)
	if err != nil {
		return nil
	}
	var metas []verdict.WorkerMeta
	for _, name := range verdict.WorkerMetaFiles(names) {
		text, err := w.Files.Read(filepath.Join(artifacts, name))
		if err != nil {
			continue
		}
		if meta, ok := verdict.ReadWorkerMeta(text); ok {
			metas = append(metas, meta)
		}
	}
	return metas
}

// sessionRecords counts one session's subagent calls and collects the provider
// errors its transcripts recorded.
func (w World) sessionRecords(dir string) (int, []string) {
	names, err := w.Files.List(dir)
	if err != nil {
		return 0, nil
	}
	calls := 0
	var errors []string
	for _, name := range verdict.TranscriptFiles(names) {
		lines := w.fileLines(filepath.Join(dir, name))
		calls += verdict.SubagentCalls(lines)
		errors = append(errors, verdict.SessionErrors(lines)...)
	}
	return calls, errors
}

// verifyHeadroom checks that a session, its workers and a Codex worker all
// reach the model through the proxy.
func (w World) verifyHeadroom(plan verdict.Plan) int {
	worst := verdict.Report{Status: verdict.Pass}
	for _, target := range plan.Targets {
		report := w.headroomTarget(target)
		w.say(string(target), report)
		worst = verdict.Worse(worst, report)
	}
	return verdict.ExitCode(worst.Status)
}

func (w World) headroomTarget(target verdict.Target) verdict.Report {
	exe, found := w.Host.Look("headroom")
	if !found {
		return verdict.Stopped(verdict.NoHeadroom)
	}
	switch target {
	case verdict.CodexTarget:
		return w.headroomCodex(exe)
	case verdict.RtkTarget:
		return w.headroomRtk(exe)
	}
	key, _ := w.jevKey()
	if key == "" {
		return verdict.Stopped(verdict.NoHeadroomKey)
	}
	return w.headroomClaude(exe, key)
}

// dedicated is a proxy of this check's own, logging every request's messages
// into a scratch directory that is removed afterwards. The log holds message
// content, so it never leaves that directory.
func (w World) dedicated(exe string, use func(port int, log, dir string) verdict.Report) verdict.Report {
	dir, remove, err := w.Files.TempDir("jev-headroom-verify")
	if err != nil {
		return failed(fmt.Sprintf("no scratch directory (%v)", err))
	}
	defer remove()
	log := filepath.Join(dir, "requests.jsonl")
	port, err := w.Proxy.FreePort()
	if err != nil {
		return failed(fmt.Sprintf("no free port (%v)", err))
	}
	command := append(proxy.Command(exe, port), "--log-file", log, "--log-messages")
	running, err := w.Proxy.Start(command, proxy.Env(w.Environ), filepath.Join(dir, "proxy.out"))
	if err != nil {
		return failed(fmt.Sprintf("the headroom proxy did not start (%v)", err))
	}
	defer func() {
		running.Stop()
		// Let Windows release the log before the directory goes.
		w.Clock.Sleep(time.Second)
	}()
	if !w.waitUntilReady(running, port) {
		return failed(fmt.Sprintf("the headroom proxy did not get ready on %d", port))
	}
	return use(port, log, dir)
}

// waitUntilReady is awaitProxy with the longer deadline a check may wait.
func (w World) waitUntilReady(running StartedProxy, port int) bool {
	deadline := w.Clock.Now().Add(proxyWait)
	for {
		if w.Proxy.Health(port).IsHeadroom() {
			return true
		}
		if !running.Alive() || !w.Clock.Now().Before(deadline) {
			return false
		}
		w.Clock.Sleep(readyPoll)
	}
}

// proxied are the messages of every request the proxy logged.
func (w World) proxied(log string) [][]verdict.Message {
	return verdict.Requests(verdict.ReadRows(w.fileLines(log)))
}

func (w World) headroomClaude(exe, key string) verdict.Report {
	return w.dedicated(exe, func(port int, log, dir string) verdict.Report {
		hookLog := filepath.Join(dir, "hook.log")
		env := launch.Env(w.Environ, "claude", key, false, false)
		env["JEV_HOOK_LOG"] = hookLog
		env = proxy.ClaudeEnv(env, port)
		extra, err := w.claudeSessionArgs()
		if err != nil {
			return failed(fmt.Sprintf("no worker definitions (%v)", err))
		}
		command := []string{
			w.exe("claude"), "-p", headroomPrompt,
			"--model", launch.Sonnet, "--effort", verdict.SessionEffort,
		}
		command = append(command, extra...)
		command = append(command, "--output-format", "stream-json", "--verbose")
		result, err := w.Host.Run(command, env, "", verifyTimeout)
		if err != nil {
			return failed(fmt.Sprintf("Claude Code did not run (%v)", err))
		}
		hookLines := w.fileLines(hookLog)
		requests := w.proxied(log)
		return verdict.AnalyzeHeadroom(verdict.SplitLines(result.Stdout),
			launch.ReadRecords(hookLines), requests)
	})
}

func (w World) headroomCodex(exe string) verdict.Report {
	return w.dedicated(exe, func(port int, log, dir string) verdict.Report {
		// Hand the runner this proxy the way a real launch finds one: through
		// the record, in a state directory of this check's own.
		if err := w.Proxy.WriteRecord(filepath.Join(dir, "headroom.json"), proxy.WriteRecord(port, w.Clock.Now())); err != nil {
			return failed(fmt.Sprintf("cannot record the port (%v)", err))
		}
		env := maps.Clone(w.Environ)
		env["JEV_HEADROOM_STATE_DIR"] = dir
		delete(env, "JEV_HEADROOM")
		result, err := w.Host.Run([]string{w.Self, "codex-exec"}, env, codexPrompt, verifyTimeout)
		if err != nil {
			return failed(fmt.Sprintf("the Codex runner did not run (%v)", err))
		}
		return verdict.AnalyzeCodexRun(result.Code, result.Stdout, result.Stderr,
			verdict.ReadRows(w.fileLines(log)))
	})
}

func (w World) headroomRtk(exe string) verdict.Report {
	rtk, found := w.rtkExe()
	if !found {
		return verdict.Stopped(verdict.NoRtk)
	}
	return w.dedicated(exe, func(port int, log, dir string) verdict.Report {
		env := proxy.ClaudeEnv(launch.Env(w.Environ, "claude", "", false, false), port)
		// Empty: rtk counts only what this session ran.
		work := filepath.Join(dir, "work")
		if err := w.Files.MkdirAll(work); err != nil {
			return failed(fmt.Sprintf("no work directory (%v)", err))
		}
		command := []string{
			w.exe("claude"), "-p", rtkPrompt,
			"--model", launch.Sonnet, "--effort", verdict.SessionEffort,
			"--allowedTools", "Bash", "--output-format", "stream-json", "--verbose",
		}
		result, err := w.Host.RunIn(work, command, env, "", verifyTimeout)
		if err != nil {
			return failed(fmt.Sprintf("Claude Code did not run (%v)", err))
		}
		counted, err := w.Host.RunIn(work, []string{rtk, "gain", "-p", "--format", "json"},
			w.Environ, "", askTimeout)
		commands := verdict.Unknown
		if err == nil {
			commands = verdict.RtkCount(counted.Code, counted.Stdout)
		}
		return verdict.AnalyzeRtk(verdict.SplitLines(result.Stdout), w.proxied(log), commands)
	})
}

// rtkExe is the rtk this machine runs; mise installs it, so it may not be on
// PATH at all.
func (w World) rtkExe() (string, bool) {
	if exe, found := w.Host.Look("rtk"); found {
		return exe, true
	}
	mise, found := w.Host.Look("mise")
	if !found {
		return "", false
	}
	result, err := w.Host.Run([]string{mise, "which", "rtk"}, w.Environ, "", askTimeout)
	if err != nil {
		return "", false
	}
	return verdict.MiseWhich(result.Code, result.Stdout)
}
