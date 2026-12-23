// Package compression holds the payloads whose compression headroom's runbook
// publishes, and turns the server's answers into that table.
package compression

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/goccy/go-json"
)

// rows is what the published table used: enough for a compressor to find
// something, and few enough that a run takes seconds.
const rows = 700

// Payload is one text to compress.
type Payload struct{ Label, Text string }

// Payloads are the same bytes on every run, so that a moved ratio means that
// the compressor moved.
func Payloads() []Payload {
	return []Payload{
		{fmt.Sprintf("%d log lines", rows), logLines()},
		{fmt.Sprintf("%d-object JSON array", rows), jsonArray()},
		{fmt.Sprintf("%d-line `ls -la` listing", rows), listing()},
		{"repetitive prose", prose()},
	}
}

func repeat(count int, separator string, line func(i int) string) string {
	lines := make([]string, count)
	for i := range lines {
		lines[i] = line(i)
	}
	return strings.Join(lines, separator)
}

func logLines() string {
	return repeat(rows, "\n", func(i int) string {
		return fmt.Sprintf("2026-10-02T04:%02d:%02dZ INFO  worker[%d] request_id=req-%05d status=200 latency_ms=%d path=/v1/items/%d",
			i%60, i%60, i%8, i, 12+i%40, i)
	})
}

// jsonArray is written by hand: its bytes are pinned, and an encoder's are not.
func jsonArray() string {
	return "[\n" + repeat(rows, ",\n", func(i int) string {
		tags := strings.Join([]string{`      "alpha"`, `      "beta"`}[:i%2+1], ",\n")
		return fmt.Sprintf("  {\n    \"id\": %d,\n    \"name\": \"item-%d\",\n    \"active\": %t,\n    \"score\": %s,\n    \"tags\": [\n%s\n    ]\n  }",
			i, i, i%3 == 0, score(i*37), tags)
	}) + "\n]"
}

// score writes hundredths with one decimal at least and no zero after it.
func score(hundredths int) string {
	return strings.TrimSuffix(fmt.Sprintf("%d.%02d", hundredths/100, hundredths%100), "0")
}

func listing() string {
	return repeat(rows, "\n", func(i int) string {
		return fmt.Sprintf("-rw-r--r--  1 nino  staff  %8d Oct  2 04:%02d file_%04d.txt", 1000+i*7, i%60, i)
	})
}

func prose() string {
	return repeat(rows/7, "\n", func(int) string {
		return "The quick brown fox jumps over the lazy dog, and then it considers whether jumping was in fact the correct decision at all."
	})
}

// StartID is the id of the request that opens a session.
const StartID = 1

// CallID is the id of the request for the payload at index i.
func CallID(i int) int { return StartID + 1 + i }

// Request is one JSON-RPC message to the server. Without an ID it is a
// notification, which has no answer.
type Request struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params"`
}

// Start opens the session.
func Start() Request {
	return Request{"2.0", StartID, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]string{"name": "headroom-compress-measure", "version": "2"},
	}}
}

// Calls follow the answer to Start.
func Calls(payloads []Payload) []Request {
	calls := []Request{{"2.0", 0, "notifications/initialized", map[string]any{}}}
	for i, p := range payloads {
		calls = append(calls, Request{"2.0", CallID(i), "tools/call", map[string]any{
			"name":      "headroom_compress",
			"arguments": map[string]string{"content": p.Text},
		}})
	}
	return calls
}

// Measurement counts one payload's characters before and after. A Missing
// reason says that there is no "after".
type Measurement struct {
	Label         string
	Before, After int
	Missing       string
}

type answer struct {
	Error  json.RawMessage `json:"error"`
	Result struct {
		Content []struct {
			Text string `json:"text"`
		} `json:"content"`
	} `json:"result"`
}

// NeverStarted is the result when Start got no answer.
func NeverStarted(payloads []Payload) []Measurement {
	var measured []Measurement
	for _, p := range payloads {
		measured = append(measured, Measurement{p.Label, utf8.RuneCountInString(p.Text), 0, "server never initialized"})
	}
	return measured
}

// Read takes the server's answer to the tools/call of this payload, or nothing
// when none came.
func (p Payload) Read(message []byte) Measurement {
	compressed, missing := compressedText(message)
	return Measurement{p.Label, utf8.RuneCountInString(p.Text), utf8.RuneCountInString(compressed), missing}
}

func compressedText(message []byte) (text, missing string) {
	if len(message) == 0 {
		return "", "no answer within the timeout"
	}
	var a answer
	err := json.Unmarshal(message, &a)
	if len(a.Error) > 0 {
		return "", "server error: " + clip(string(a.Error), 120)
	}
	var content strings.Builder
	for _, part := range a.Result.Content {
		content.WriteString(part.Text)
	}
	if err != nil || content.Len() == 0 {
		return "", "the answer carried no content"
	}
	var body struct {
		Compressed *string `json:"compressed"`
	}
	if err := json.Unmarshal([]byte(content.String()), &body); err != nil {
		return "", fmt.Sprintf("the content was not JSON: %q", clip(content.String(), 80))
	}
	if body.Compressed == nil {
		return "", "the content had no `compressed` string"
	}
	return *body.Compressed, ""
}

func clip(s string, limit int) string {
	return string([]rune(s)[:min(limit, utf8.RuneCountInString(s))])
}

// Table is the Markdown that the runbook publishes. A payload without a ratio
// is named in it, and returned.
func Table(version string, measured []Measurement) (table string, missing []Measurement) {
	lines := []string{"# " + version, "", "| payload | ratio |", "|---|---|"}
	var counts []string
	for _, m := range measured {
		cell, after := "1.000 -- unchanged", strconv.Itoa(m.After)
		if m.After < m.Before {
			cell = fmt.Sprintf("**%.3f**", float64(m.After)/float64(m.Before))
		}
		if m.Missing != "" {
			cell, after = "NOT MEASURED -- "+m.Missing, "-"
			missing = append(missing, m)
		}
		lines = append(lines, fmt.Sprintf("| %s | %s |", m.Label, cell))
		counts = append(counts, fmt.Sprintf("%s: %d -> %s chars", m.Label, m.Before, after))
	}
	return strings.Join(append(append(lines, ""), counts...), "\n") + "\n", missing
}
