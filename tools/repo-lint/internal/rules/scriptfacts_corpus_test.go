package rules_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/hironow/dotfiles/tools/repo-lint/internal/load"
	"github.com/hironow/dotfiles/tools/repo-lint/internal/rules"
)

const (
	corpusBinaryOnly = "tests/unit/corpus_binary_only.json"
	corpusFiles      = "tools/agent-hooks/internal/guardcorpus/files-guard.jsonl"
	corpusPayloads   = "tools/agent-hooks/internal/guardcorpus/payloads.jsonl"
	corpusRTK        = "tools/agent-hooks/internal/toolhookcorpus/rtk.jsonl"
	corpusFormatter  = "tools/agent-hooks/internal/toolhookcorpus/formatter.jsonl"
)

type rawCorpus map[string]string

func projectCorpus(t *testing.T, raw rawCorpus) (rules.Rule, rules.Inputs) {
	t.Helper()
	root := t.TempDir()
	for _, rule := range rules.All("linux", time.Time{}) {
		if rule.ID != "corpus-difference-facts" {
			continue
		}
		in := rules.Inputs{}
		for _, input := range rule.Inputs {
			name := filepath.Join(root, filepath.FromSlash(input.Path))
			text, ok := raw[input.Path]
			if !ok {
				t.Fatalf("no fixture for %s", input.Path)
			}
			if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(name, []byte(text), 0o600); err != nil {
				t.Fatal(err)
			}
			v, err := (load.Files{Root: root}).Load(input)
			if err != nil {
				t.Fatal(err)
			}
			in[input.Path] = v
		}
		return rule, in
	}
	t.Fatal("missing corpus rule")
	return rules.Rule{}, nil
}

func checkCorpus(t *testing.T, raw rawCorpus) []rules.Finding {
	t.Helper()
	rule, in := projectCorpus(t, raw)
	return rule.Check(in)
}

func corpusBase() rawCorpus {
	return rawCorpus{
		corpusBinaryOnly: `{"fixed-guard-failure":["bug","path","TestGuard"]}`,
		corpusFiles:      `{"bsd":{},"gnu":{"difference":"pass-diagnostic"},"difference":"fixed-guard-failure"}` + "\n",
		corpusPayloads:   `{"runs":[{"difference":""}]}` + "\n",
		corpusRTK:        `{"runs":[{"difference":"parity+noise"}],"difference":"fixed-guard-failure"}`,
		corpusFormatter:  `{"runs":[{"difference":""}]}`,
	}
}

func TestCorpusDifferenceFacts(t *testing.T) {
	if got := checkCorpus(t, corpusBase()); len(got) != 0 {
		t.Fatal(got)
	}
	edit := func(path, old, new string) func(rawCorpus) {
		return func(raw rawCorpus) {
			if !strings.Contains(raw[path], old) {
				t.Fatalf("invalid fixture: %s", path)
			}
			raw[path] = strings.Replace(raw[path], old, new, 1)
		}
	}
	for _, tc := range []struct {
		name   string
		change func(rawCorpus)
		want   string
	}{
		{"bsd difference", edit(corpusFiles, `"bsd":{}`, `"bsd":{"difference":"pass-diagnostic+fixed-guard-failure"}`), "test_no_corpus_claims_a_binary_only_fix"},
		{"gnu difference", edit(corpusFiles, "pass-diagnostic", "pass-diagnostic+fixed-guard-failure"), "test_no_corpus_claims_a_binary_only_fix"},
		{"payload difference", edit(corpusPayloads, `"difference":""`, `"difference":"+fixed-guard-failure+"`), "test_no_corpus_claims_a_binary_only_fix"},
		{"rtk difference", edit(corpusRTK, "parity+noise", "fixed-guard-failure+fixed-guard-failure"), "test_no_corpus_claims_a_binary_only_fix"},
		{"formatter difference", edit(corpusFormatter, `"difference":""`, `"difference":"fixed-guard-failure"`), "test_no_corpus_claims_a_binary_only_fix"},
		{"blank JSON line", edit(corpusFiles, "\n", "\n\n"), "test_no_corpus_claims_a_binary_only_fix"},
		{"required difference missing", edit(corpusPayloads, `"difference":""`, `"else":""`), "test_no_corpus_claims_a_binary_only_fix"},
		{"missing flavor", edit(corpusFiles, `"bsd":{}`, `"other":{}`), "test_no_corpus_claims_a_binary_only_fix"},
		{"required runs missing", edit(corpusRTK, `"runs":`, `"other":`), "test_no_corpus_claims_a_binary_only_fix"},
		{"invalid registry", edit(corpusBinaryOnly, "{", "["), "test_no_corpus_claims_a_binary_only_fix"},
		{"invalid UTF-8 registry", edit(corpusBinaryOnly, "bug", "\xff"), "test_no_corpus_claims_a_binary_only_fix"},
		{"invalid UTF-8 corpus", edit(corpusRTK, "parity+noise", "\xff"), "test_no_corpus_claims_a_binary_only_fix"},
		{"trailing JSON", edit(corpusPayloads, `{"runs":`, `{} {"runs":`), "test_no_corpus_claims_a_binary_only_fix"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := corpusBase()
			tc.change(raw)
			got := checkCorpus(t, raw)
			if len(got) != 1 || got[0].Rule != "corpus-difference-facts" || !strings.Contains(got[0].Message, tc.want) {
				t.Fatalf("got %v, want %s", got, tc.want)
			}
		})
	}
}

func TestCorpusRunsKeepPythonIterationSemantics(t *testing.T) {
	cases := []struct {
		name     string
		runs     string
		wantFail bool
	}{
		{"empty array", `[]`, false},
		{"array of runs", `[{"difference":"parity"},{"difference":""}]`, false},
		{"array with binary-only label", `[{"difference":"fixed-guard-failure"}]`, true},
		{"array of strings", `["difference"]`, true},
		{"array of null", `[null]`, true},
		{"empty dict", `{}`, false},
		// Python iterates dict keys and string characters, then rejects their
		// string["difference"] lookup with TypeError.
		{"dict of runs", `{"first":{"difference":"parity"}}`, true},
		{"dict with empty key", `{"":{"difference":"parity"}}`, true},
		{"empty string", `""`, false},
		{"string", `"parity"`, true},
		{"unicode string", `"界"`, true},
		// Null, numbers and booleans raise TypeError before iteration, even
		// when Python considers their value false.
		{"null", `null`, true},
		{"zero", `0`, true},
		{"integer", `1`, true},
		{"float", `1.5`, true},
		{"false", `false`, true},
		{"true", `true`, true},
	}
	for _, path := range []string{corpusPayloads, corpusRTK, corpusFormatter} {
		for _, tc := range cases {
			t.Run(path+"/"+tc.name, func(t *testing.T) {
				in := corpusBase()
				in[path] = `{"runs":` + tc.runs + `}`
				got := checkCorpus(t, in)
				if (len(got) != 0) != tc.wantFail {
					t.Fatalf("runs=%s: want failure %t, got %v", tc.runs, tc.wantFail, got)
				}
				if tc.wantFail && (len(got) != 1 || !strings.Contains(got[0].Message, "test_no_corpus_claims_a_binary_only_fix")) {
					t.Fatalf("expected the corpus fact to fail: %v", got)
				}
			})
		}
	}
}

func TestCorpusIgnoresLargeNumbersOutsideDifferences(t *testing.T) {
	for _, path := range []string{corpusFiles, corpusPayloads, corpusRTK, corpusFormatter} {
		t.Run(path, func(t *testing.T) {
			in := corpusBase()
			in[path] = strings.ReplaceAll(in[path], "{", `{"ignored":1e400,`)
			in[path] = strings.ReplaceAll(in[path], ",}", "}")
			if got := checkCorpus(t, in); len(got) != 0 {
				t.Fatalf("unused numbers must not change difference checks: %v", got)
			}
		})
	}
}

func TestCorpusIgnoresNonFiniteNumbersOutsideDifferences(t *testing.T) {
	for _, literal := range []string{"NaN", "Infinity", "-Infinity"} {
		for _, path := range []string{corpusFiles, corpusPayloads, corpusRTK, corpusFormatter} {
			t.Run(literal+"/"+path, func(t *testing.T) {
				in := corpusBase()
				in[path] = strings.Replace(in[path], "{", `{"ignored":[`+literal+`,{"nested":`+literal+`}],`, 1)
				if got := checkCorpus(t, in); len(got) != 0 {
					t.Fatalf("unused Python JSON constants must not change difference checks: %v", got)
				}
			})
		}
	}
}

func TestCorpusJSONConstantsKeepLabelsAndSyntax(t *testing.T) {
	for _, label := range []string{"NaN", "Infinity", "-Infinity", `escaped\"NaN`, `escaped\\Infinity`} {
		t.Run(label, func(t *testing.T) {
			in := corpusBase()
			in[corpusBinaryOnly] = `{"` + label + `":["bug","path","TestGuard"]}`
			in[corpusPayloads] = `{"runs":[{"difference":"` + label + `"}]}`
			got := checkCorpus(t, in)
			if len(got) != 1 || !strings.Contains(got[0].Message, "is binary-only, but a corpus holds it") {
				t.Fatalf("quoted constants must still be checked as labels: %v", got)
			}
		})
	}
	for _, literal := range []string{"NaN", "Infinity", "-Infinity", "Infinitye5", "NaNx", "+Infinity", "-NaN"} {
		t.Run(literal+" is not a string", func(t *testing.T) {
			in := corpusBase()
			in[corpusPayloads] = `{"runs":[{"difference":` + literal + `}]}`
			if got := checkCorpus(t, in); len(got) == 0 {
				t.Fatal("non-string and invalid values must still be rejected")
			}
		})
	}
	for _, literal := range []string{"Infinitye5", "NaNx", "+Infinity", "-NaN"} {
		t.Run(literal+" is invalid even when ignored", func(t *testing.T) {
			in := corpusBase()
			in[corpusPayloads] = `{"runs":[],"ignored":` + literal + `}`
			if got := checkCorpus(t, in); len(got) == 0 {
				t.Fatal("invalid syntax must still be rejected")
			}
		})
	}
}

func TestCorpusDifferencesKeepPythonSemantics(t *testing.T) {
	for _, difference := range []string{"FIXED-guard-failure", "fixed-guard-failure-extra", " fixed-guard-failure", "fixed-guard-failure "} {
		in := corpusBase()
		in[corpusPayloads] = `{"runs":[{"difference":"` + difference + `"}]}`
		if got := checkCorpus(t, in); len(got) != 0 {
			t.Errorf("exact case-sensitive labels: %v", got)
		}
	}
	in := corpusBase()
	in[corpusFiles] = strings.ReplaceAll(in[corpusFiles], "\n", "\r")
	in[corpusRTK] = in[corpusRTK] + "\u0085" + in[corpusRTK] + "\u2028"
	if got := checkCorpus(t, in); len(got) != 0 {
		t.Errorf("universal newlines and splitlines: %v", got)
	}
	in[corpusBinaryOnly] = `{"": ["bug","path","TestEmpty"]}`
	if got := checkCorpus(t, in); len(got) == 0 {
		t.Error("literal + split retains empty labels")
	}
}

func TestCorpusProjectionErrorOrdering(t *testing.T) {
	const prefix = "test_no_corpus_claims_a_binary_only_fix: "
	for _, tc := range []struct{ name, text, problem string }{
		{"second value", "{\"runs\":[]}\n{\"runs\":[]} {}", corpusPayloads + ":2: expected exactly one JSON value"},
		{"invalid suffix", "{\"runs\":[]}\n{\"runs\":[]} !", corpusPayloads + ":2: expected exactly one JSON value"},
		{"earlier semantic error", "{}\n!", corpusPayloads + ":1: runs is not iterable"},
		{"whole-file encoding error", "{}\n\xff", corpusPayloads + " must decode as strict UTF-8"},
		{"two newline passes", "{\"runs\":[]}\r\r\n{\"runs\":[]}", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := corpusBase()
			raw[corpusPayloads] = tc.text
			got := checkCorpus(t, raw)
			if tc.problem == "" {
				if len(got) != 0 {
					t.Fatal(got)
				}
				return
			}
			if len(got) != 1 || got[0].Path != corpusBinaryOnly || got[0].Message != prefix+tc.problem {
				t.Fatalf("got %v; want %s", got, tc.problem)
			}
		})
	}
}

func TestCorpusDistinguishesAbsentAndEmptyProjections(t *testing.T) {
	raw := corpusBase()
	raw[corpusBinaryOnly] = "null"
	raw[corpusPayloads] = ""
	for _, path := range []string{corpusBinaryOnly, corpusPayloads} {
		t.Run(path, func(t *testing.T) {
			rule, in := projectCorpus(t, raw)
			if got := rule.Check(in); len(got) != 0 {
				t.Fatalf("valid empty input: %v", got)
			}
			delete(in, path)
			got := rule.Check(in)
			if len(got) != 1 || !strings.Contains(got[0].Message, "missing projection: "+path) {
				t.Fatalf("absent projection: %v", got)
			}
		})
	}
}

const prefix = "test_no_corpus_claims_a_binary_only_fix: "

// withDefaults fills the projections a case did not name, so only the
// projection under test can be the first problem.
func withDefaults(in rules.Inputs) rules.Inputs {
	if _, ok := in[corpusBinaryOnly]; !ok {
		in[corpusBinaryOnly] = rules.CorpusRegistry{Encoded: true}
	}
	for _, path := range []string{corpusFiles, corpusPayloads, corpusRTK, corpusFormatter} {
		if _, ok := in[path]; !ok {
			in[path] = rules.CorpusRows{Encoded: true}
		}
	}
	return in
}

func corpusRule(t *testing.T) rules.Rule {
	t.Helper()
	for _, r := range rules.All("linux", time.Time{}) {
		if r.ID == "corpus-difference-facts" {
			return r
		}
	}
	t.Fatal("missing corpus rule")
	return rules.Rule{}
}

func TestCorpusCoreOwnsWordingPrecedenceAndOrder(t *testing.T) {
	rule := corpusRule(t)
	validRows := func(lines ...rules.CorpusLine) rules.CorpusRows {
		return rules.CorpusRows{Encoded: true, Lines: lines}
	}
	difference := rules.CorpusLine{Entry: map[string]any{"runs": []any{map[string]any{"difference": "a-key+z-key"}}}}
	for _, tc := range []struct {
		name string
		in   rules.Inputs
		want []string
	}{
		{"wrong typed projection", withDefaults(rules.Inputs{
			corpusPayloads: "not rows",
		}), []string{prefix + "missing projection: " + corpusPayloads}},
		{"registry decode error wins over a row problem", withDefaults(rules.Inputs{
			corpusBinaryOnly: rules.CorpusRegistry{Encoded: true, DecodeProblem: "boom"},
			corpusPayloads:   validRows(rules.CorpusLine{DecodeProblem: "row problem"}),
		}), []string{prefix + corpusBinaryOnly + ": boom"}},
		{"two row problems report the earlier input path", withDefaults(rules.Inputs{
			corpusPayloads: validRows(rules.CorpusLine{DecodeProblem: "payload problem"}),
			corpusRTK:      validRows(rules.CorpusLine{DecodeProblem: "rtk problem"}),
		}), []string{prefix + corpusPayloads + ":1: payload problem"}},
		{"registry conflicts keep sorted order", withDefaults(rules.Inputs{
			corpusBinaryOnly: rules.CorpusRegistry{Encoded: true, Keys: []string{"z-key", "a-key"}},
			corpusPayloads:   validRows(difference),
		}), []string{prefix + "a-key is binary-only, but a corpus holds it", prefix + "z-key is binary-only, but a corpus holds it"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got []string
			for _, f := range rule.Check(tc.in) {
				got = append(got, f.Message)
			}
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}
