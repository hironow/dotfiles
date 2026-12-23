// Command headroom-compress-measure measures what headroom's compressor does to
// four fixed payloads, over a real `headroom mcp serve`, and prints the table
// that docs/runbook/jev-launchers.md publishes.
//
// Exit 0 means that every payload has a ratio, 1 that one has none, and 2 that
// headroom could not be started.
package main

import (
	"bufio"
	"cmp"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/headroom-compress-measure/internal/compression"
)

// connection is a server's standard input and output.
type connection struct {
	in  io.WriteCloser
	out io.Reader
}

// patience says how long to wait for the start, and for one answer. The first
// answer also pays for loading the compressor.
type patience struct{ start, answer time.Duration }

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	executable := append(args, "headroom")[0]
	version, err := exec.CommandContext(context.Background(), executable, "--version").Output() //nolint:gosec // G204: the operator names the headroom to measure
	if err != nil {
		fmt.Fprintf(stderr, "headroom-compress-measure: %s --version: %v\n", executable, err)
		return 2
	}
	server := exec.CommandContext(context.Background(), executable, "mcp", "serve") //nolint:gosec // G204: the operator names the headroom to measure
	// Forced and never inherited: a measurement must not turn the beacon on.
	server.Env = append(os.Environ(), "HEADROOM_BEACON=off", "DO_NOT_TRACK=1")
	in, inErr := server.StdinPipe()
	out, outErr := server.StdoutPipe()
	if err := cmp.Or(inErr, outErr, server.Start()); err != nil {
		fmt.Fprintf(stderr, "headroom-compress-measure: %s mcp serve: %v\n", executable, err)
		return 2
	}
	measured := measure(connection{in, out}, compression.Payloads(), patience{time.Minute, 4 * time.Minute})
	_ = server.Process.Kill()
	_ = server.Wait()
	return report(strings.TrimSpace(string(version)), measured, stdout, stderr)
}

func report(version string, measured []compression.Measurement, stdout, stderr io.Writer) int {
	table, missing := compression.Table(version, measured)
	fmt.Fprint(stdout, table)
	if len(missing) == 0 {
		return 0
	}
	fmt.Fprintf(stderr, "\nheadroom-compress-measure: FAILED -- %d of %d payload(s) produced no ratio:\n", len(missing), len(measured))
	for _, m := range missing {
		fmt.Fprintf(stderr, "  - %s: %s\n", m.Label, m.Missing)
	}
	return 1
}

// measure sends every payload to one server. It keeps the server's input open
// to the end: at its end the server drops the calls that it still works on.
func measure(server connection, payloads []compression.Payload, wait patience) []compression.Measurement {
	defer server.in.Close()
	requests := json.NewEncoder(server.in) // a server that is gone gives no answer either
	answers := collect(server.out)
	_ = requests.Encode(compression.Start())
	if answers.wait(compression.StartID, wait.start) == nil {
		return compression.NeverStarted(payloads)
	}
	for _, call := range compression.Calls(payloads) {
		_ = requests.Encode(call)
	}
	measured := make([]compression.Measurement, len(payloads))
	for i, p := range payloads {
		measured[i] = p.Read(answers.wait(compression.CallID(i), wait.answer))
	}
	return measured
}

// inbox keeps every answer, because a server may answer out of order.
type inbox struct {
	lines <-chan []byte
	seen  map[int][]byte
}

func collect(out io.Reader) inbox {
	lines := make(chan []byte, 64)
	go func() {
		defer close(lines)
		reader := bufio.NewReader(out)
		for {
			line, err := reader.ReadBytes('\n')
			if err != nil {
				return
			}
			lines <- line
		}
	}()
	return inbox{lines, map[int][]byte{}}
}

// wait returns the answer to id, or nil after the limit or the server's end.
func (b inbox) wait(id int, limit time.Duration) []byte {
	deadline := time.After(limit)
	for b.seen[id] == nil {
		select {
		case line, open := <-b.lines:
			if !open {
				return nil
			}
			var header struct {
				ID int `json:"id"`
			}
			if err := json.Unmarshal(line, &header); err == nil {
				b.seen[header.ID] = line
			}
		case <-deadline:
			return nil
		}
	}
	return b.seen[id]
}
