package main

import (
	"io"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/headroom-compress-measure/fake"
	"github.com/hironow/dotfiles/tools/headroom-compress-measure/internal/compression"
)

// dial connects to a server in this process.
func dial(serve func(in io.Reader, out io.Writer)) connection {
	inReader, inWriter := io.Pipe()
	outReader, outWriter := io.Pipe()
	go func() {
		serve(inReader, outWriter)
		_ = inReader.Close()
		_ = outWriter.Close()
	}()
	return connection{inWriter, outReader}
}

var soon = patience{start: 5 * time.Second, answer: 5 * time.Second}

func TestEveryPayloadIsMeasured(t *testing.T) {
	payloads := compression.Payloads()
	got := measure(dial(fake.Server{Pending: len(payloads), Limit: len(payloads)}.Serve), payloads, soon)
	if len(got) != len(payloads) {
		t.Fatalf("%+v", got)
	}
	for i, m := range got {
		if m.Label != payloads[i].Label || m.Missing != "" || m.After != len(payloads[i].Text)/2 {
			t.Errorf("%+v", m)
		}
	}
}

func TestAServerThatStops(t *testing.T) {
	payloads := compression.Payloads()
	got := measure(dial(fake.Server{Pending: len(payloads), Limit: 1}.Serve), payloads, soon)
	if got[0].Missing != "" {
		t.Errorf("the answered payload: %+v", got[0])
	}
	for _, m := range got[1:] {
		if m.Missing == "" {
			t.Errorf("not answered, but %+v", m)
		}
	}
}

func TestAServerThatNeverStarts(t *testing.T) {
	silent := func(in io.Reader, _ io.Writer) { _, _ = io.Copy(io.Discard, in) }
	for name, connect := range map[string]connection{
		"gone":   dial(func(io.Reader, io.Writer) {}),
		"silent": dial(silent),
	} {
		got := measure(connect, compression.Payloads(), patience{start: 50 * time.Millisecond, answer: time.Minute})
		if len(got) != 4 {
			t.Fatalf("%s: %+v", name, got)
		}
		for _, m := range got {
			if m.Missing != "server never initialized" {
				t.Errorf("%s: %+v", name, m)
			}
		}
	}
}

func TestReport(t *testing.T) {
	var stdout, stderr strings.Builder
	if code := report("headroom 1", []compression.Measurement{{Label: "a", Before: 4, After: 1}}, &stdout, &stderr); code != 0 || !strings.Contains(stdout.String(), "| a | **0.250** |") || stderr.Len() != 0 {
		t.Errorf("exit %d, %q, %q", code, stdout.String(), stderr.String())
	}
	if code := report("headroom 1", []compression.Measurement{{Label: "a", Before: 4, Missing: "gone"}}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "1 of 1 payload(s) produced no ratio") || !strings.Contains(stderr.String(), "  - a: gone\n") {
		t.Errorf("exit %d, %q", code, stderr.String())
	}
}
