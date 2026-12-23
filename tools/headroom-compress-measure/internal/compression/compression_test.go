package compression

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"testing"
)

// The runbook publishes a ratio for each payload. Two versions of headroom can
// only be compared over the same bytes, so changing a payload means measuring
// the published table again.
func TestPayloadsAreTheMeasuredBytes(t *testing.T) {
	want := []struct {
		label  string
		length int
		digest string
	}{
		{"700 log lines", 71289, "e5078f356157f23b9002653d7e08f1cf372b7eb3662e037b4553b2afc6dfb186"},
		{"700-object JSON array", 90879, "e47b83f3b5294dedc7e1a0e43f6a0ef46fc09df1dcf613d8031664e5143e4c85"},
		{"700-line `ls -la` listing", 44099, "8ffd5de2eb5ca25d3c554fcd4dfe58ac9802ef7c437311876693f7009aa397e4"},
		{"repetitive prose", 12399, "5ff8650b13849ee0f07b5f09d88ffe8a0c910ec93e68474733558de62c27461a"},
	}
	got := Payloads()
	if len(got) != len(want) {
		t.Fatalf("%d payloads", len(got))
	}
	for i, w := range want {
		sum := sha256.Sum256([]byte(got[i].Text))
		if got[i].Label != w.label || len(got[i].Text) != w.length || hex.EncodeToString(sum[:]) != w.digest {
			t.Errorf("%s: %d bytes, %x", got[i].Label, len(got[i].Text), sum)
		}
	}
}

func TestReading(t *testing.T) {
	payload := Payload{"p", strings.Repeat("x", 10)}
	for name, tc := range map[string]struct {
		answer string
		want   Measurement
	}{
		"compressed":         {`{"id":10,"result":{"content":[{"type":"text","text":"{\"compressed\":\"日本\"}"}]}}`, Measurement{"p", 10, 2, ""}},
		"in two parts":       {`{"result":{"content":[{"text":"{\"compressed\":"},{"type":"image"},{"text":"\"abc\"}"}]}}`, Measurement{"p", 10, 3, ""}},
		"to nothing":         {`{"result":{"content":[{"text":"{\"compressed\":\"\"}"}]}}`, Measurement{"p", 10, 0, ""}},
		"silence":            {``, Measurement{"p", 10, 0, "no answer within the timeout"}},
		"an error":           {`{"error":{"code":-1,"message":"boom"}}`, Measurement{"p", 10, 0, `server error: {"code":-1,"message":"boom"}`}},
		"a long error":       {`{"error":"` + strings.Repeat("e", 200) + `"}`, Measurement{"p", 10, 0, `server error: "` + strings.Repeat("e", 119)}},
		"no result":          {`{"id":10}`, Measurement{"p", 10, 0, "the answer carried no content"}},
		"not JSON inside":    {`{"result":{"content":[{"text":"Error: no such tool"}]}}`, Measurement{"p", 10, 0, `the content was not JSON: "Error: no such tool"`}},
		"no compressed":      {`{"result":{"content":[{"text":"{\"error\":\"empty\"}"}]}}`, Measurement{"p", 10, 0, "the content had no `compressed` string"}},
		"compressed no text": {`{"result":{"content":[{"text":"{\"compressed\":3}"}]}}`, Measurement{"p", 10, 0, `the content was not JSON: "{\"compressed\":3}"`}},
		"broken":             {`{"result":3}`, Measurement{"p", 10, 0, "the answer carried no content"}},
	} {
		if got := payload.Read([]byte(tc.answer)); got != tc.want {
			t.Errorf("%s: %+v, want %+v", name, got, tc.want)
		}
	}
}

func TestTable(t *testing.T) {
	got, missing := Table("headroom, version 0.0.0", []Measurement{
		{"logs", 1000, 250, ""},
		{"prose", 500, 500, ""},
		{"longer", 500, 501, ""},
		{"lost", 1000, 0, "no answer within the timeout"},
	})
	want := `# headroom, version 0.0.0

| payload | ratio |
|---|---|
| logs | **0.250** |
| prose | 1.000 -- unchanged |
| longer | 1.000 -- unchanged |
| lost | NOT MEASURED -- no answer within the timeout |

logs: 1000 -> 250 chars
prose: 500 -> 500 chars
longer: 500 -> 501 chars
lost: 1000 -> - chars
`
	if got != want {
		t.Errorf("got\n%s", got)
	}
	if len(missing) != 1 || missing[0].Label != "lost" {
		t.Errorf("missing %+v", missing)
	}
}

func TestASession(t *testing.T) {
	payloads := Payloads()
	calls := Calls(payloads)
	if start := Start(); start.ID != StartID || start.Method != "initialize" {
		t.Errorf("%+v", start)
	}
	if calls[0].ID != 0 || calls[0].Method != "notifications/initialized" || len(calls) != len(payloads)+1 {
		t.Errorf("%d calls, first %+v", len(calls), calls[0])
	}
	for i, call := range calls[1:] {
		if call.ID != CallID(i) || call.ID == StartID || call.Method != "tools/call" {
			t.Errorf("%d: id %d, %s", i, call.ID, call.Method)
		}
	}
	for i, m := range NeverStarted(payloads) {
		if m != (Measurement{payloads[i].Label, len(payloads[i].Text), 0, "server never initialized"}) {
			t.Errorf("%+v", m)
		}
	}
}
