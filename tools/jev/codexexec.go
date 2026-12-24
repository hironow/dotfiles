package main

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
	"github.com/hironow/dotfiles/tools/jev/internal/launch"
	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// askTimeout bounds one call to another program that a launch waits for.
const askTimeout = 5 * time.Second

// codexTimeout bounds one Codex run. A worker that has not finished by then is
// not going to.
const codexTimeout = 30 * time.Minute

// runCodexExec is the command runner pi-subagents calls for a Codex worker:
// the prompt arrives on standard input and the final message leaves on
// standard output. The built-in adapters fix their arguments and cannot pick a
// model, so this one adds the model and the effort Jev chose.
func (w World) runCodexExec(argv []string, stdin io.Reader) int {
	sandbox, err := launch.Sandbox(argv)
	if err != nil {
		fmt.Fprintln(w.Err, err)
		return 2
	}
	prompt, err := io.ReadAll(io.LimitReader(stdin, maxPayload))
	if err != nil {
		fmt.Fprintf(w.Err, "jev codex-exec: cannot read the prompt (%v)\n", err)
		return 1
	}
	key, _ := w.jevKey()
	model, level := w.chooseCodex(string(prompt), key)
	fmt.Fprintf(w.Err, "Jev: codex %s / %s (%s)\n", model, level, sandbox)
	w.appendLog(launch.Record{Kind: "codex-exec", Model: model, Effort: level})
	// Codex is given the model, the effort and the proxy, never the Jev key:
	// it asks nothing of Jev itself.
	env := keyfile.Without(w.Environ)
	baseURL := ""
	// Through the same proxy a session uses, when one can be had.
	if port := w.proxyPort(nil); port > 0 {
		env = proxy.CodexEnv(env, port)
		baseURL = proxy.CodexBaseURL(port)
	}
	scratch, clean, err := w.Files.TempDir("jev-codex")
	if err != nil {
		fmt.Fprintf(w.Err, "jev codex-exec: no scratch directory (%v)\n", err)
		return 1
	}
	defer clean()
	final := filepath.Join(scratch, "final-message.txt")
	command, err := launch.ExecCommand(model, level, sandbox, final, baseURL)
	if err != nil {
		fmt.Fprintln(w.Err, err)
		return 2
	}
	if resolved, found := w.Host.Look(command[0]); found {
		command[0] = resolved
	}
	result, err := w.Host.Run(command, env, string(prompt), codexTimeout)
	if err != nil {
		fmt.Fprintf(w.Err, "jev codex-exec: %v\n", err)
		return 1
	}
	if result.Code != 0 {
		return result.Code
	}
	message, err := w.Files.Read(final)
	if err != nil || strings.TrimSpace(message) == "" {
		fmt.Fprintln(w.Err, "codex exec wrote no final message")
		return 1
	}
	fmt.Fprint(w.Out, strings.TrimSpace(message))
	return 0
}
