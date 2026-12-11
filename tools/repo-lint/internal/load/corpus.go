package load

import (
	"errors"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/goccy/go-json"
	"github.com/hironow/dotfiles/tools/repo-lint/internal/rules"
)

func corpusRegistry(text string, valid bool) rules.CorpusRegistry {
	if !valid {
		return rules.CorpusRegistry{}
	}
	registry := rules.CorpusRegistry{Encoded: true}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &raw); err != nil {
		registry.DecodeProblem = err.Error()
		return registry
	}
	registry.Keys = slices.Collect(maps.Keys(raw))
	return registry
}

func corpusRows(text string, valid bool) rules.CorpusRows {
	rows := rules.CorpusRows{Encoded: valid}
	if !valid {
		return rows
	}
	for _, line := range rules.CorpusJSONLines(text) {
		// Every line stays in the projection; the core decides which problem
		// to report. A malformed line contributes no entry.
		var row rules.CorpusLine
		decoder := json.NewDecoder(strings.NewReader(line))
		decoder.UseNumber()
		if err := decoder.Decode(&row.Entry); err != nil {
			row.DecodeProblem = "decode JSON: " + err.Error()
		} else if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
			row.DecodeProblem = "expected exactly one JSON value"
		}
		rows.Lines = append(rows.Lines, row)
	}
	return rows
}
