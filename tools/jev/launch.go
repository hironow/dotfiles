package main

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
)

// runLaunch starts Claude Code or Pi for one session, routed by Jev.
func (w World) runLaunch(argv []string) int {
	parsed, err := launch.ParseArgs(argv)
	if err != nil {
		w.tell(err.Error())
		return 2
	}
	key, _ := w.jevKey()
	level := w.sessionEffort(parsed, key)
	w.tell(fmt.Sprintf("Jev: %s Sonnet 5.5 / %s", parsed.Host, level))
	model := launch.Sonnet
	extension, codexAgents := false, false
	if parsed.OnPi() {
		model, err = w.piRoute()
		if err != nil {
			w.tell(err.Error())
			return 1
		}
		w.tell("Pi route: " + model)
		extension, codexAgents = w.extensionReady(), w.codexAgentsReady()
	}
	var extra []string
	if launch.WireWorkers(parsed) {
		extra, err = w.claudeSessionArgs()
		if err != nil {
			w.tell(fmt.Sprintf("Jev: no worker definitions (%v); launching without them", err))
		}
	}
	command := launch.Command(parsed.Host, parsed.Prompt, level, model, extra, parsed.Resume)
	env := w.headroomEnv(parsed.Host, launch.Env(w.Environ, parsed.Host, key, extension, codexAgents))
	code, err := w.Host.Replace(w.onPath(command), env)
	if err != nil {
		w.tell(fmt.Sprintf("Jev: cannot start %s (%v)", parsed.Host, err))
		return 1
	}
	return code
}

// onPath names a command's program by the full path it has on PATH. Windows
// would otherwise look in the current directory first, and an executable left
// in a checkout under work must never win over the installed one.
func (w World) onPath(command []string) []string {
	program, _ := w.Host.Look(command[0])
	return append([]string{cmp.Or(program, command[0])}, command[1:]...)
}

// claudeSessionArgs inject the hook and the worker definitions into this
// session only.
func (w World) claudeSessionArgs() ([]string, error) {
	settings, err := json.Marshal(launch.ClaudeSettings(w.hookCommand()))
	if err != nil {
		return nil, err
	}
	agents, err := json.Marshal(launch.WorkerAgents())
	if err != nil {
		return nil, err
	}
	return []string{"--settings", string(settings), "--agents", string(agents)}, nil
}

// hookCommand is the command Claude Code runs for the worker hook. Claude Code
// runs a hook through bash on every OS (Git Bash on Windows), and bash eats
// backslashes, so the path is written with forward slashes and quoted for a
// POSIX shell.
func (w World) hookCommand() string {
	return launch.ShellQuoted(filepath.ToSlash(w.Self)) + " hook agent"
}

// piHome is the Pi home this machine uses.
func (w World) piHome() string {
	return cmp.Or(w.Environ["PI_CODING_AGENT_DIR"], filepath.Join(w.Home, ".pi", "agent"))
}

// extensionReady says whether the key may be handed to the Pi extension, and
// says out loud why not when it may not. It is handed over only when the file
// in the Pi home is our own link, or our source byte for byte: a copy that
// merely keeps our first line is not the code we are about to trust with a key.
//
// The quiet cases are the ones that bite. After a `git pull` that changes the
// extension, every launch finds a stale copy until `just deploy` runs, and the
// Jev route would go dead without a word.
func (w World) extensionReady() bool {
	source := filepath.Join(w.Checkout, filepath.FromSlash(piagent.ExtensionSource))
	destination := filepath.Join(w.piHome(), "extensions", "jev-sonnet-fallback.ts")
	wanted, err := w.Files.Read(source)
	if err != nil {
		w.tell(fmt.Sprintf("Jev: cannot read the extension source (%v); no key for Pi", err))
		return false
	}
	placed, err := w.Files.Placed(destination, source)
	if err != nil {
		w.tell(fmt.Sprintf("Jev: cannot read %s (%v); no key for Pi", destination, err))
		return false
	}
	state := piagent.ExtensionKeyState(wanted, placed)
	w.tell(piagent.KeyAdvice(state, destination, placed)...)
	return state == piagent.ExtensionCurrent
}

// codexAgentsReady says whether the Jev-aware Codex agents are in the Pi home,
// and whether they are the ones this checkout renders.
func (w World) codexAgentsReady() bool {
	var texts []string
	for _, name := range piagent.CodexAgents() {
		text, err := w.Files.Read(filepath.Join(w.piHome(), "agents", name))
		if err != nil {
			return false
		}
		texts = append(texts, text)
	}
	return piagent.AgentsStart(w.Self, texts)
}

// The reasons a Pi launch cannot pick a route. Both are shown to the operator
// exactly as written, so each one opens with Jev's own name.
var (
	//nolint:staticcheck // ST1005: printed to the operator as written; Jev is the service's name.
	errPiMissing = errors.New("Jev: pi is not installed")
	//nolint:staticcheck // ST1005: printed to the operator as written; Jev is the service's name.
	errNoPiProvider = errors.New("Jev: no authenticated Pi Sonnet 5.5 provider (run pi /login)")
)

// piRoute is the first provider that can serve Sonnet 5.5 here.
func (w World) piRoute() (string, error) {
	env := launch.Env(w.Environ, "pi", "", false, false)
	exe, found := w.Host.Look("pi")
	if !found {
		return "", errPiMissing
	}
	for _, route := range launch.Routes() {
		result, err := w.Host.Run([]string{exe, "auth", "check", "--provider", route.Provider},
			env, "", askTimeout)
		if err != nil {
			continue
		}
		if launch.ProviderReady(result.Code, result.Stdout) {
			return route.Provider + "/" + route.Model, nil
		}
	}
	return "", errNoPiProvider
}
