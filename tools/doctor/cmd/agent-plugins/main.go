// Command agent-plugins keeps what dotfiles gives the agents of this machine:
// the plugins every Claude home shares, EGM for Codex and Antigravity, and
// the declared MCP servers.
//
// It changes an agent only through the agent's own command line, and only a
// home that exists. After every change it reads the place again: only what
// the place itself confirms is reported as fixed. An answer that cannot be
// read stops the work there and is never taken for "nothing there".
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"time"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/plugins"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

const usage = `agent-plugins -- keep the plugins and MCP servers that dotfiles gives the agents

  claude         the shared plugins, in every Claude home
  codex-agy      EGM for Codex and Antigravity, at the release Pi has, and no
                 plugin whose hooks open a window
  headroom-mcp   headroom's MCP server, in every Claude home, egress off
  mcp            the declared MCP servers, for every agent; what needs a
                 secret or a sign-in is only explained

  --check        report, and change nothing
  --egm-only     claude: touch nothing but EGM
  --root <dir>   the checkout with the declarations (default: here)

Every finding is one "LEVEL name - detail" line. The exit code is 1 when one
of them is a warning, and 2 for a command line nobody can read.

AGENT_PLUGINS_HOME points a run at another user's home, for a rehearsal.`

const (
	// callLimit is the time one call of an agent may take.
	callLimit = 180 * time.Second
	// probeLimit is the time a language server has to say its version.
	probeLimit = 10 * time.Second
	// checkBudget is the time of a whole --check. It ends before the doctor
	// stops waiting, so that a home that hangs costs only its own lines.
	checkBudget = 240 * time.Second
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout))
}

func run(args []string, out io.Writer) int {
	command, err := plugins.ParseArguments(args)
	if err != nil {
		fmt.Fprintln(out, report.Line{Level: report.Err, Name: "agent-plugins-arguments", Detail: err.Error()})
		return 2
	}
	if command.Help {
		fmt.Fprintln(out, usage)
		return 0
	}
	t, err := thisMachine(command.Root, out)
	if err != nil {
		fmt.Fprintln(out, report.Line{Level: report.Err, Name: "agent-plugins", Detail: err.Error()})
		return 2
	}
	return t.do(command)
}

// tool is the shell around the core: this machine through the ports.
type tool struct {
	files  port.Files
	disk   port.Folders
	agents port.AgentCli
	out    io.Writer
	// root is the full path of the checkout, user the home with the agents.
	root, user string
	// env is what a child gets.
	env []string
	// said are the lines of this run so far.
	said []report.Line
}

func thisMachine(root string, out io.Writer) (*tool, error) {
	user, err := os.UserHomeDir()
	rehearsal := os.Getenv("AGENT_PLUGINS_HOME")
	if rehearsal != "" {
		// A child runs in another folder, so it needs the full path.
		rehearsal, err = filepath.Abs(rehearsal)
		user = rehearsal
	}
	if err != nil {
		return nil, err
	}
	root, err = filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	return &tool{
		files: system.Files{}, disk: system.Folders{}, agents: system.AgentCli{}, out: out,
		root: root, user: user, env: homes.Rehearsal(os.Environ(), rehearsal),
	}, nil
}

// variables is the environment to look a variable up in.
func (t *tool) variables() []string { return homes.Readable(runtime.GOOS, t.env) }

func (t *tool) do(command plugins.Command) int {
	ctx, cancel := context.WithCancel(context.Background())
	if command.Check {
		ctx, cancel = context.WithTimeout(ctx, checkBudget)
	}
	defer cancel()
	switch command.Name {
	case plugins.ClaudePlugins:
		t.claude(ctx, command)
	case plugins.CodexAgyPlugins:
		t.codexAgy(ctx, command.Check)
	case plugins.HeadroomMcp:
		t.headroom(ctx, command.Check)
	case plugins.DeclaredMcp:
		t.declaredMcp(ctx, command.Check)
	}
	return report.Count(t.said).CheckerExitCode()
}

// say prints lines at once: a home takes a while, and what a later one does
// must not swallow them.
func (t *tool) say(lines ...report.Line) {
	for _, line := range lines {
		fmt.Fprintln(t.out, line)
	}
	t.said = append(t.said, lines...)
}

// inRoot is a path below the checkout, given as a slash path.
func (t *tool) inRoot(name string) string { return filepath.Join(t.root, filepath.FromSlash(name)) }

// claudeFolders are the managed Claude homes that exist here. A missing one is
// never made.
func (t *tool) claudeFolders() ([]string, error) {
	raw, err := t.disk.ReadFile(t.inRoot(homes.Declaration))
	if err != nil {
		return nil, err
	}
	declared, err := homes.Declared(raw, homes.Claude)
	if err != nil {
		return nil, err
	}
	var folders []string
	for _, folder := range declared {
		if info, err := t.files.Stat(filepath.Join(t.user, folder)); err == nil && info.IsDir {
			folders = append(folders, folder)
		}
	}
	return folders, nil
}

// claudeHomes are the `claude` of this machine and the homes it works in.
func (t *tool) claudeHomes() (seat, []string, error) {
	if _, err := t.agents.Look("claude"); err != nil {
		return seat{}, nil, errors.New("claude not on PATH: mise install")
	}
	folders, err := t.claudeFolders()
	return t.seat("claude"), folders, err
}

// seat is where an agent's programs run: a folder, a whole environment, and
// where each program is.
type seat struct {
	agents   port.AgentCli
	folder   string
	env      []string
	programs map[string]string
}

// seat finds the programs. One that is not there stays unknown.
func (t *tool) seat(names ...string) seat {
	s := seat{agents: t.agents, folder: t.user, env: t.env, programs: map[string]string{}}
	for _, name := range names {
		if path, err := t.agents.Look(name); err == nil {
			s.programs[name] = path
		}
	}
	return s
}

// jev is the built Jev binary, whatever this OS calls it.
func (t *tool) jev() string { return t.inRoot("output/jev/jev") }

// ask runs one command and returns what it said. A program that is not there,
// could not start or gave no answer in time has an exit code of its own.
func (s seat) ask(ctx context.Context, limit time.Duration, command []string) machine.Answer {
	program, found := s.programs[command[0]]
	if !found {
		return machine.Answer{ExitCode: 127, Stderr: command[0] + " is not on this machine"}
	}
	ctx, cancel := context.WithTimeout(ctx, limit)
	defer cancel()
	out, err := s.agents.RunIn(ctx, s.folder, s.env, program, command[1:]...)
	if err != nil {
		return machine.Answer{Found: true, ExitCode: 127, Stderr: err.Error()}
	}
	return machine.Answer{Found: true, ExitCode: out.ExitCode, Stdout: out.Stdout, Stderr: out.Stderr}
}

// settle brings one place to what is declared. steps reads the place and says
// what is wrong there.
func (s seat) settle(ctx context.Context, check bool, outcome *reconcile.Outcome, steps func() ([]reconcile.Step, error)) {
	todo, err := steps()
	if err != nil {
		outcome.Unreadable(err)
		return
	}
	if check || len(todo) == 0 {
		outcome.Report(todo)
		return
	}
	for _, step := range todo {
		if outcome.Leaves(step) {
			continue
		}
		for _, command := range step.Commands {
			if answer := s.ask(ctx, callLimit, command); !answer.Worked() {
				outcome.Failed(step, command, answer)
				break
			}
		}
	}
	left, err := steps()
	if err != nil {
		outcome.Unreadable(err)
		return
	}
	outcome.Settle(todo, left)
}
