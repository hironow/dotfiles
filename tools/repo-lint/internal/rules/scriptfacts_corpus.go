package rules

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	corpusBinaryOnly = "tests/unit/corpus_binary_only.json"
	corpusFiles      = "tools/agent-hooks/internal/guardcorpus/files-guard.jsonl"
	corpusPayloads   = "tools/agent-hooks/internal/guardcorpus/payloads.jsonl"
	corpusRTK        = "tools/agent-hooks/internal/toolhookcorpus/rtk.jsonl"
	corpusFormatter  = "tools/agent-hooks/internal/toolhookcorpus/formatter.jsonl"
)

// The corpus projections carry decode evidence only; the wording, the
// path:line prefix and which problem wins are the core's decisions. Encoded
// reports strict UTF-8; DecodeProblem holds the decoder's own error detail,
// if any. Rows keep every line, so core can also see the valid lines after
// a malformed one.
type (
	CorpusRegistry struct {
		Keys          []string
		DecodeProblem string
		Encoded       bool
	}
	CorpusLine struct {
		Entry         map[string]any
		DecodeProblem string
	}
	CorpusRows struct {
		Lines   []CorpusLine
		Encoded bool
	}
)

// CorpusText applies the universal-newline conversion after the loader's
// CRLF conversion. The original Python test rejected invalid bytes file-wide.
func CorpusText(text string) (string, bool) {
	return newUniversalNewlines().Replace(text), utf8.ValidString(text)
}

// CorpusJSONLines keeps quoted labels unchanged, but normalizes Python's
// nonfinite numeric tokens. Their values never enter label checks.
func CorpusJSONLines(text string) []string {
	constants := regexp.MustCompile(`"(?:\\.|[^"\\])*"|-?Infinity|NaN`)
	lines := pySplitlines(text)
	for i, line := range lines {
		lines[i] = constants.ReplaceAllStringFunc(line, func(token string) string {
			if token[0] == '"' {
				return token
			}
			return "null"
		})
	}
	return lines
}

func corpusDifferenceFacts() Rule {
	const id = "corpus-difference-facts"
	return Rule{
		ID: id, Why: "corpora never claim a fix that only the binary can show",
		Inputs: []Input{{Path: corpusBinaryOnly, Format: CorpusKeys}, {Path: corpusFiles, Format: CorpusJSONL}, {Path: corpusPayloads, Format: CorpusJSONL}, {Path: corpusRTK, Format: CorpusJSONL}, {Path: corpusFormatter, Format: CorpusJSONL}},
		check: func(in Inputs) []Finding {
			r := &report{rule: id, path: corpusBinaryOnly}
			for _, problem := range corpusNoBinaryOnly(in) {
				r.add("test_no_corpus_claims_a_binary_only_fix: %s", problem)
			}
			return r.out
		},
	}
}

func corpusNoBinaryOnly(in Inputs) []string {
	registry, ok := in[corpusBinaryOnly].(CorpusRegistry)
	if !ok {
		return []string{"missing projection: " + corpusBinaryOnly}
	}
	if !registry.Encoded {
		return []string{corpusBinaryOnly + " must decode as strict UTF-8"}
	}
	if registry.DecodeProblem != "" {
		return []string{corpusBinaryOnly + ": " + registry.DecodeProblem}
	}
	used := map[string]bool{}
	for _, path := range []string{corpusFiles, corpusPayloads, corpusRTK, corpusFormatter} {
		rows, ok := in[path].(CorpusRows)
		if !ok {
			return []string{"missing projection: " + path}
		}
		if !rows.Encoded {
			return []string{path + " must decode as strict UTF-8"}
		}
		for i, row := range rows.Lines {
			if row.DecodeProblem != "" {
				return []string{fmt.Sprintf("%s:%d: %s", path, i+1, row.DecodeProblem)}
			}
			differences, err := corpusLineDifferences(row.Entry, path == corpusFiles)
			if err != nil {
				return []string{fmt.Sprintf("%s:%d: %v", path, i+1, err)}
			}
			for _, difference := range differences {
				for part := range strings.SplitSeq(difference, "+") {
					used[part] = true
				}
			}
		}
	}
	var out []string
	for _, name := range slices.Sorted(slices.Values(registry.Keys)) {
		if used[name] {
			out = append(out, name+" is binary-only, but a corpus holds it")
		}
	}

	return out
}

func corpusLineDifferences(entry map[string]any, flavors bool) ([]string, error) {
	var selected []map[string]any
	if flavors {
		for _, flavor := range []string{"bsd", "gnu"} {
			t, ok := table(entry, flavor)
			if !ok {
				return nil, fmt.Errorf("missing %s object", flavor)
			}
			selected = append(selected, t)
		}
	} else {
		runs, err := corpusRuns(entry["runs"])
		if err != nil {
			return nil, err
		}
		for _, run := range runs {
			t, ok := run.(map[string]any)
			if !ok {
				return nil, errors.New("run must be an object")
			}
			selected = append(selected, t)
		}
	}
	var out []string
	for _, t := range selected {
		difference, ok := str(t, "difference")
		if !ok {
			if _, present := t["difference"]; present || !flavors {
				return nil, errors.New("missing or non-string difference")
			}
		}
		out = append(out, difference)
	}
	return out, nil
}

func corpusRuns(value any) ([]any, error) {
	switch runs := value.(type) {
	case []any:
		return runs, nil
	case map[string]any:
		if len(runs) == 0 {
			return nil, nil
		}
	case string:
		if runs == "" {
			return nil, nil
		}
	default:
		return nil, errors.New("runs is not iterable")
	}
	// Nonempty dicts and strings yield strings; Python cannot index these
	// with ["difference"]. Empty iterables never reach that lookup.
	return nil, errors.New("run string cannot be indexed by difference")
}
