package main

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"time"

	"github.com/hironow/dotfiles/tools/jev/internal/keyfile"
	"github.com/hironow/dotfiles/tools/jev/internal/launch"
	"github.com/hironow/dotfiles/tools/jev/internal/proxy"
)

// askTimeout bounds one call to another program that a launch waits for.
const askTimeout = 5 * time.Second

// noTimeout is for a Codex run: how long a worker may take is up to whoever
// started it, and they can end it.
const noTimeout = 0

// maxInput bounds what is read from standard input, so a broken caller cannot
// make this hold a whole machine's memory.
const maxInput = 4 << 20

var errInputTooBig = errors.New("standard input holds more than 4 MiB")

// readInput reads all of standard input, or refuses it. It never hands on the
// first part of something longer.
func readInput(stdin io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(stdin, maxInput+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxInput {
		return nil, errInputTooBig
	}
	return data, nil
}

// runCodexExec is the command runner pi-subagents calls for a Codex worker:
// the prompt arrives on standard input and the final message leaves on
// standard output. The built-in adapters fix their arguments and cannot pick a
// model, so this one adds the model and the effort Jev chose.
func (w World) runCodexExec(argv []string, stdin io.Reader) int {
	sandbox, err := launch.Sandbox(argv)
	if err != nil {
		w.tell(err.Error())
		return 2
	}
	prompt, err := readInput(stdin)
	if err != nil {
		w.tell(fmt.Sprintf("jev codex-exec: cannot take the prompt (%v)", err))
		return 1
	}
	key, _ := w.jevKey()
	model, level := w.chooseCodex(string(prompt), key)
	w.tell(fmt.Sprintf("Jev: codex %s / %s (%s)", model, level, sandbox))
	w.appendLog(launch.Record{Kind: "codex-exec", Model: model, Effort: level})
	// Codex is given the model, the effort and the proxy, never the Jev key:
	// it asks nothing of Jev itself. It goes through the same proxy a session
	// uses, when one can be had.
	env, baseURL := proxy.CodexRoute(keyfile.Without(w.Environ), w.proxyPort(func(int) {}))
	scratch, clean, err := w.Files.TempDir("jev-codex")
	if err != nil {
		w.tell(fmt.Sprintf("jev codex-exec: no scratch directory (%v)", err))
		return 1
	}
	defer clean()
	final := filepath.Join(scratch, "final-message.txt")
	command, err := launch.ExecCommand(model, level, sandbox, final, baseURL)
	if err != nil {
		w.tell(err.Error())
		return 2
	}
	result, err := w.Host.Run(w.onPath(command), env, string(prompt), noTimeout)
	if err != nil {
		w.tell(fmt.Sprintf("jev codex-exec: %v", err))
		return 1
	}
	// A run that failed may have written no final message at all.
	message, _ := w.Files.Read(final)
	answer := launch.ReadCodexRun(result.Code, result.Stderr, message)
	w.tell(answer.Err...)
	fmt.Fprint(w.Out, answer.Out)
	return answer.Code
}
