package main

import (
	"bytes"
	"encoding/xml"
	"fmt"

	"github.com/hironow/dotfiles/tools/ci-audit/internal/shardcheck"
)

type junitCase struct {
	Class string  `xml:"classname,attr"`
	Name  string  `xml:"name,attr"`
	Time  float64 `xml:"time,attr"`
	shardcheck.OutcomeElements
}

type junitSuite struct {
	Cases []junitCase `xml:"testcase"`
}

type junitRoot struct {
	Suites []junitSuite `xml:"testsuite"`
	Cases  []junitCase  `xml:"testcase"`
}

// parseJUnit reads a JUnit report and returns every testcase with its outcome.
func parseJUnit(data []byte) ([]shardcheck.Case, error) {
	var root junitRoot
	// Decode only the fixed, nonrecursive JUnit fields below. The standard decoder
	// runs in strict mode, with no custom entities or external resource resolver.
	dec := xml.NewDecoder(bytes.NewReader(data)) //nolint:gosec // G709: typed report data, not executable objects.
	if err := dec.Decode(&root); err != nil {
		return nil, fmt.Errorf("read junit: %w", err)
	}
	raw := append([]junitCase(nil), root.Cases...)
	for _, s := range root.Suites {
		raw = append(raw, s.Cases...)
	}
	cases := make([]shardcheck.Case, 0, len(raw))
	for _, c := range raw {
		cases = append(cases, shardcheck.Case{Key: shardcheck.Key{Class: c.Class, Name: c.Name}, Seconds: c.Time, Outcome: c.Outcome()})
	}
	return cases, nil
}
