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
	raw, err := io.ReadAll(io.LimitReader(stdin, maxPayload))
	if err != nil {
		w.note("could not read the hook payload", err)
		return 0
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		w.note("the hook payload is not an object", err)
		return 0
	}
	request := launch.Delegation(payload)
	if request == nil {
		return 0
	}
	prompt, _ := request.ToolInput["prompt"].(string)
	key, _ := w.jevKey()
	var decision *launch.Decision
	if request.Codex {
		model, level := w.chooseCodex(prompt, key)
		decision = request.Decide(level, model)
	} else {
		decision = request.Decide(w.chooseEffort(prompt, key), "")
	}
	if decision == nil {
		return 0
	}
	w.record(decision.Record)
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

// maxPayload bounds what the hook reads, so a broken caller cannot make it
// hold a whole machine's memory.
const maxPayload = 4 << 20

// record writes one line of evidence for the live verification. It never holds
// the prompt or the key.
func (w World) record(entry launch.Record) {
	w.appendLog(entry)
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
