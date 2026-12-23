// Package fake holds an MCP server that compresses in memory.
package fake

import (
	"bufio"
	"io"
	"strings"

	"github.com/goccy/go-json"
)

// Server answers every request once Pending of them are there, the last one
// first. It ends without an answer to the calls after Limit.
type Server struct{ Pending, Limit int }

type request struct {
	ID     int    `json:"id"`
	Method string `json:"method"`
	Params struct {
		Name      string `json:"name"`
		Arguments struct {
			Content string `json:"content"`
		} `json:"arguments"`
	} `json:"params"`
}

// Serve reads requests until the client goes away. A log line comes first, as
// real servers print some.
func (s Server) Serve(in io.Reader, out io.Writer) {
	write := func(v any) {
		if line, err := json.Marshal(v); err == nil {
			_, _ = out.Write(append(line, '\n'))
		}
	}
	_, _ = io.WriteString(out, "starting\n{broken\n")
	var calls []request
	ready := false
	lines := bufio.NewReader(in)
	for {
		line, err := lines.ReadBytes('\n')
		if err != nil {
			return
		}
		var r request
		if json.Unmarshal(line, &r) != nil {
			return
		}
		switch r.Method {
		case "initialize":
			write(map[string]any{"jsonrpc": "2.0", "id": r.ID, "result": map[string]any{}})
		case "notifications/initialized":
			ready = true
		case "tools/call":
			calls = append(calls, r)
		}
		if !ready || len(calls) < s.Pending {
			continue
		}
		for i := min(len(calls), s.Limit) - 1; i >= 0; i-- {
			half := calls[i].Params.Arguments.Content
			half = half[:len(half)/2]
			if calls[i].Params.Name != "headroom_compress" {
				half = ""
			}
			body, _ := json.Marshal(map[string]string{"compressed": strings.Clone(half)})
			write(map[string]any{"jsonrpc": "2.0", "id": calls[i].ID, "result": map[string]any{
				"content": []map[string]string{{"type": "text", "text": string(body)}},
			}})
		}
		return
	}
}
