package main

import (
	"fmt"
	"io"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/launch"
)

// runHook answers Claude Code's PreToolUse hook for a delegated call.
//
// It fails open: whatever goes wrong, the call is left exactly as Claude Code
// sent it. Unlike the launcher it came from, it says why in the hook log, so
// that a Jev route that has been dead for weeks is visible.
func (w World) runHook(stdin io.Reader) int {
	raw, err := readInput(stdin)
	if err != nil {
		w.note("could not read the hook payload", err)
		return 0
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		w.note("the hook payload is not an object", err)
		return 0
	}
	request, found := launch.Delegation(payload)
	if !found {
		return 0
	}
	key, source := w.jevKey()
	if !source.HasLine {
		// Without a key there is no Jev to ask, and the call stays exactly as
		// the session made it.
		return 0
	}
	decision := request.Decide(w.route(request, key))
	w.appendLog(decision.Record)
	answer, err := json.Marshal(decision.Event)
	if err != nil {
		w.note("could not write the hook answer", err)
		return 0
	}
	if _, err := w.Out.Write(answer); err != nil {
		w.note("could not send the hook answer", err)
	}
	return 0
}

// route asks Jev how a delegated call should run: the model, for a Codex
// worker, and the effort.
func (w World) route(request launch.Request, key string) (string, string) {
	if request.Codex {
		return w.chooseCodex(request.Prompt(), key)
	}
	return "", w.chooseEffort(request.Prompt(), key)
}

// Note is a line the hook writes when it did nothing, so that a dead Jev route
// is visible instead of silent. It carries no prompt and no key.
type Note struct {
	Kind   string `json:"kind"`
	What   string `json:"what"`
	Detail string `json:"detail"`
}

// note records why the hook did nothing. The launch is never stopped for it.
func (w World) note(what string, err error) {
	w.appendLog(Note{Kind: "hook-error", What: what, Detail: fmt.Sprint(err)})
}

// appendLog writes one JSON line to the hook log, when one is configured. The
// line is written in a single call, so a reader never sees half of it.
func (w World) appendLog(entry any) {
	path := w.Environ["JEV_HOOK_LOG"]
	if path == "" {
		return
	}
	line, err := json.Marshal(entry)
	if err != nil {
		return
	}
	_ = w.Files.Append(path, string(line)+"\n")
}
