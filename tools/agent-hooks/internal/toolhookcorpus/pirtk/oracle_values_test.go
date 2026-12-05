package pirtk

import (
	"reflect"
	"slices"
	"testing"
)

func TestScenarioEnvAcceptsOnlyTheScenarioSwitch(t *testing.T) {
	for _, tt := range []struct {
		key      string
		accepted bool
	}{{"RTK_DISABLED", true}, {"EXAMPLE", false}} {
		t.Run(tt.key, func(t *testing.T) {
			env, err := scenarioEnv("root", "record", Scenario{Fake: Fake{Path: "absent"}, Env: map[string]string{tt.key: "1"}})
			if (err == nil) != tt.accepted {
				t.Fatalf("scenarioEnv returned %v; want accepted=%t", err, tt.accepted)
			}
			if tt.accepted && !slices.Contains(env, tt.key+"=1") {
				t.Errorf("switch missing from scenario environment %v", env)
			}
		})
	}
}

func TestParseArgvPreservesCompleteRecords(t *testing.T) {
	for _, tt := range []struct {
		name, log string
		want      [][]string
	}{
		{"empty-log", "", [][]string{}},
		{"two-records", "first\x00\x1esecond\x00\x00\x1e", [][]string{{"first"}, {"second", ""}}},
		{"missing-record-terminator", "first\x00", nil},
		{"missing-argument-terminator", "first\x1e", nil},
		{"empty-record", "\x1e", nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseArgv([]byte(tt.log))
			if (err != nil) != (tt.want == nil) || (err == nil && !reflect.DeepEqual(got, tt.want)) {
				t.Errorf("parseArgv = %#v, %v; want %#v (error for malformed records)", got, err, tt.want)
			}
		})
	}
}
