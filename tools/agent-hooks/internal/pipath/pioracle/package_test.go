package pioracle_test

import (
	"bytes"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/pipath/pioracle"
)

func TestFindUsesTheSharedPiPackage(t *testing.T) {
	node, root, err := pioracle.FindPackage()
	if err != nil {
		t.Skip(err)
	}
	pathNode, module, err := pioracle.Find()
	if err != nil {
		t.Fatal(err)
	}
	if pathNode != node || module != filepath.Join(root, "dist", "core", "tools", "path-utils.js") {
		t.Fatalf("path oracle found %q, %q outside the shared package", pathNode, module)
	}
}

func TestASCIILineEscapesWhatLineSplittersBreakOn(t *testing.T) {
	// U+2028, U+0085, and others end a line for some tools; every
	// non-ASCII character is escaped, and the line still reads back the same.
	value := "a b\u0085c d\U0001F600e雪\u0080\uffff"
	line, err := json.Marshal(map[string]string{"k": value})
	if err != nil {
		t.Fatal(err)
	}
	escaped := pioracle.ASCIILine(line)
	for _, b := range escaped {
		if b > 0x7f {
			t.Fatalf("ASCIILine left a non-ASCII byte: %q", escaped)
		}
	}
	var back map[string]string
	if err := json.Unmarshal(escaped, &back); err != nil || back["k"] != value {
		t.Errorf("read back %q, %v; want %q", back["k"], err, value)
	}
}

func TestRenderParsePairsCasesWithAnswers(t *testing.T) {
	cases := []pioracle.Case{{Path: "item", Cwd: "/work", Home: "/home"}, {Path: "other", Cwd: "/else"}}
	resolved := "/work/item"
	answers := []pioracle.Answer{{Resolved: &resolved}, {Error: "example"}}
	if _, err := pioracle.Render(cases[:1], answers); err == nil {
		t.Error("Render accepted an answer with no case")
	}
	corpus, err := pioracle.Render(cases, answers)
	if err != nil {
		t.Fatal(err)
	}
	if header, _, _ := bytes.Cut(corpus, []byte("\n")); string(header) != `{"pi":"`+pioracle.PiVersion+`"}` {
		t.Errorf("wrong corpus header: %s", header)
	}
	entries, err := pioracle.Parse(corpus)
	want := []pioracle.Entry{{Case: cases[0], Answer: answers[0]}, {Case: cases[1], Answer: answers[1]}}
	if err != nil || !reflect.DeepEqual(entries, want) {
		t.Errorf("Parse returned %+v, %v; want %+v", entries, err, want)
	}
}

func TestParseRejectsInvalidCorpus(t *testing.T) {
	for _, tt := range []struct{ name, corpus, diagnostic string }{
		{"unknown-header-field", `{"pi":"` + pioracle.PiVersion + `","extra":true}`, "header:"},
		{"other-version", `{"pi":"other"}`, "other"},
		{"unknown-entry-field", `{"pi":"` + pioracle.PiVersion + `"}` + "\n" + `{"extra":true}`, "line 2:"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := pioracle.Parse([]byte(tt.corpus)); err == nil || !strings.Contains(err.Error(), tt.diagnostic) {
				t.Errorf("Parse error = %v; want a diagnostic containing %q", err, tt.diagnostic)
			}
		})
	}
}
