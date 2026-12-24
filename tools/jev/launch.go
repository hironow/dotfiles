package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
)

// runLaunch starts Claude Code or Pi for one session, routed by Jev.
func (w World) runLaunch(argv []string) int {
	parsed, err := launch.ParseArgs(argv)
	if err != nil {
		fmt.Fprintln(w.Err, err)
		return 2
	}
	key, _ := w.jevKey()
	level := w.sessionEffort(parsed.Prompt, key)
	fmt.Fprintf(w.Err, "Jev: %s Sonnet 5.5 / %s\n", parsed.Host, level)
	model := launch.Sonnet
	if parsed.Host == "pi" {
		model, err = w.piRoute()
		if err != nil {
			fmt.Fprintln(w.Err, err)
			return 1
		}
		fmt.Fprintf(w.Err, "Pi route: %s\n", model)
	}
	var extra []string
	if launch.WireWorkers(parsed) {
		extra, err = w.claudeSessionArgs()
		if err != nil {
			fmt.Fprintf(w.Err, "Jev: no worker definitions (%v); launching without them\n", err)
			extra = nil
		}
	}
	command := launch.Command(parsed.Host, parsed.Prompt, level, model, extra, parsed.Resume)
	env := w.headroomEnv(parsed.Host, launch.Env(w.Environ, parsed.Host, key,
		w.extensionReady(), w.codexAgentsReady()))
	// Resolve the program on PATH ourselves. Windows would otherwise look in
	// the current directory first, and an executable left in a checkout under
	// work must never win over the installed one.
	if resolved, found := w.Host.Look(command[0]); found {
		command[0] = resolved
	}
	code, err := w.Host.Replace(command, env)
	if err != nil {
		fmt.Fprintf(w.Err, "Jev: cannot start %s (%v)\n", parsed.Host, err)
		return 1
	}
	return code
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
	return shellQuote(filepath.ToSlash(w.Self)) + " hook agent"
}

func shellQuote(word string) string {
	if word != "" && !strings.ContainsAny(word, " \t\n\"'\\$`&|;<>()*?[]{}#~!") {
		return word
	}
	return "'" + strings.ReplaceAll(word, "'", `'\''`) + "'"
}

// piHome is the Pi home this machine uses.
func (w World) piHome() string {
	if dir := w.Environ["PI_CODING_AGENT_DIR"]; dir != "" {
		return dir
	}
	return filepath.Join(w.Home, ".pi", "agent")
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
	source := filepath.Join(w.Checkout, "config", "pi", "extensions", "jev-sonnet-fallback.ts")
	destination := filepath.Join(w.piHome(), "extensions", "jev-sonnet-fallback.ts")
	wanted, err := w.Files.Read(source)
	if err != nil {
		fmt.Fprintf(w.Err, "Jev: cannot read the extension source (%v); no key for Pi\n", err)
		return false
	}
	placed, err := w.Files.Placed(destination, source)
	if err != nil {
		fmt.Fprintf(w.Err, "Jev: cannot read %s (%v); no key for Pi\n", destination, err)
		return false
	}
	switch piagent.ExtensionKeyState(wanted, placed) {
	case piagent.ExtensionCurrent:
		return true
	case piagent.ExtensionStale:
		fmt.Fprintf(w.Err, "Jev: %s is ours but not this checkout's source; "+
			"no key for Pi. Run `just pi-extensions-install`\n", destination)
	case piagent.ExtensionMissing:
		fmt.Fprintf(w.Err, "Jev: %s is not installed; no key for Pi. "+
			"Run `just pi-extensions-install`\n", destination)
	default:
		fmt.Fprintf(w.Err, "Jev: %s is not ours; no key for Pi. Move it aside, "+
			"then run `just pi-extensions-install`\n", destination)
	}
	return false
}

// codexAgentsReady says whether the Jev-aware Codex agents are in the Pi home,
// and whether they are the ones this checkout renders. A stale agent points at
// a program that is gone, so the extension must not send a worker to it.
func (w World) codexAgentsReady() bool {
	for _, name := range []string{"codex-jev.md", "codex-jev-writer.md"} {
		path := filepath.Join(w.piHome(), "agents", name)
		text, err := w.Files.Read(path)
		if err != nil {
			return false
		}
		if !strings.Contains(text, piagent.YAMLQuoted(w.Self)) {
			return false
		}
	}
	return true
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
