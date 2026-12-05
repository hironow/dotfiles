package pirtk

import "testing"

func TestFakeScriptValidatesRecordedOutputAndTiming(t *testing.T) {
	for _, tt := range []struct {
		name    string
		rewrite Rewrite
		valid   bool
	}{
		{"no-output", Rewrite{}, true},
		{"pause-after-final-byte", Rewrite{StdoutB64: "YQ==", PauseAt: 1}, true},
		{"delayed-tail", Rewrite{LateB64: "Yg==", LateMs: 1}, true},
		{"invalid-stdout", Rewrite{StdoutB64: "?"}, false},
		{"invalid-tail", Rewrite{LateB64: "?"}, false},
		{"negative-pause", Rewrite{PauseAt: -1}, false},
		{"pause-past-end", Rewrite{PauseAt: 2, StdoutB64: "YQ=="}, false},
		{"negative-sleep", Rewrite{SleepMs: -1}, false},
		{"negative-tail-delay", Rewrite{LateMs: -1}, false},
		{"tail-without-delay", Rewrite{LateB64: "Yg=="}, false},
		{"delay-without-tail", Rewrite{LateMs: 1}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := fakeScript(Scenario{Fake: Fake{Rewrite: tt.rewrite}})
			if (err == nil) != tt.valid {
				t.Errorf("fakeScript error = %v, want valid=%t", err, tt.valid)
			}
		})
	}
}
