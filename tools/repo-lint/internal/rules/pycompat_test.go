package rules

import (
	"slices"
	"testing"
)

// The expected answers below are what CPython 3.14.5 (Unicode 16.0.0) gives
// for re.search and re.finditer on the same pattern and text.

// A shorthand inside brackets means Python's class there too.
func TestPyTranslateLeavesDanglingEscapeForRegexpParser(t *testing.T) {
	const pattern = "x\\"
	if got := pyTranslate(pattern, pattern); got != pattern {
		t.Fatalf("translated %q to %q", pattern, got)
	}
}

func TestPyCompileReadsShorthandInsideBrackets(t *testing.T) {
	for _, c := range []struct {
		pattern, text string
		span          []int // the whole match; nil when Python finds none
	}{
		{`dump/[^/\s]*\$?\{?host`, "dump/\u00a0${host}", nil}, // NBSP is \s, so [^/\s] stops at it
		{`dump/[^/\s]*\$?\{?host`, "dump/x${host}", []int{0, 12}},
		{`^@?([A-Za-z_][\w-]*)`, "aé-b x", []int{0, 5}}, // é is \w: the name runs on (5 bytes, 4 characters)
		{`npm(?:[^\w:-]|$)`, "npmé x", nil},             // é is \w, so it is not the end of the word
		{`npm(?:[^\w:-]|$)`, "npm x", []int{0, 4}},
	} {
		if got := pyRegexp(c.pattern).FindStringIndex(c.text); !slices.Equal(got, c.span) {
			t.Errorf("pyRegexp(%q) on %q = %v, want %v", c.pattern, c.text, got, c.span)
		}
	}
}

// Python's \Z is the end of the string; Go spells it \z and rejects \Z.
func TestPyCompileReadsTheEndOfTheString(t *testing.T) {
	if got := pyRegexp(`fstrim(?:\W|\Z)`).FindStringIndex("x fstrim"); !slices.Equal(got, []int{2, 8}) {
		t.Errorf(`fstrim(?:\W|\Z) on "x fstrim" = %v, want [2 8]`, got)
	}
	if !pyRegexp(`\Av\d+\z`).MatchString("v1") {
		t.Errorf(`\z must stay the end of the string`)
	}
	// An escaped backslash and b at the end is no word boundary.
	if got := pyRegexp(`x\\b`).FindStringIndex(`x\b`); !slices.Equal(got, []int{0, 3}) {
		t.Errorf(`x\\b on x\b = %v, want [0 3]`, got)
	}
}

// An edge \b is checked where Python checks it, also when the first match
// Go would pick fails there.
func TestPyCompileFindsWhatPythonFindsAtAnEdgeBoundary(t *testing.T) {
	for _, c := range []struct {
		name, pattern, text string
		found               bool
	}{
		// Go picks "i" first; Python backtracks to "install".
		{"a longer match at the same start", `\b(?:i|install)\b`, "install x", true},
		// The third a is a word character, so the only aa at a line start
		// has no boundary. (pyCompile once cut the text after the failed
		// match and took the cut for a line start.)
		{"no line start inside a line", `(?m)^\s*aa\b`, "aaa ", false},
		{"a word character before", `\bDarwin\)`, "éDarwin)", false},
		{"a word character after", `\bDarwin\b`, "Darwiné", false},
		{"a later match", `\bDarwin\)`, "éDarwin) x Darwin)", true},
	} {
		if got := pyCompile(c.pattern).Search(c.text); got != c.found {
			t.Errorf("%s: pyCompile(%q).Search(%q) = %v, want %v", c.name, c.pattern, c.text, got, c.found)
		}
	}
}

func TestPyCompileFindAllIsFinditer(t *testing.T) {
	for _, c := range []struct {
		name, pattern, text string
		want                [][]int // each match's span, then its groups' spans
	}{
		{
			"matches one character apart", "\\bthe `([a-z]+)` skill\\b", "the `a` skill the `b` skill",
			[][]int{{0, 13, 5, 6}, {14, 27, 19, 20}},
		},
		{
			"a match after a newline", `(?mi)^(USER|ENV)\b`, "USER x\nENV y",
			[][]int{{0, 4, 0, 4}, {7, 10, 7, 10}},
		},
		{
			"a word character before", `\bimport\s*\{`, "}\nimport {\n} ximport { import{",
			[][]int{{2, 10}, {23, 30}},
		},
		// The second ab follows a word character, so it has no boundary.
		{"a match right after a match", `\bab`, "abab ab", [][]int{{0, 2}, {5, 7}}},
		// The next search starts after the first match; its first character
		// is no line start.
		{"no line start after a match", `(?m)^\s*aa\b`, "aa aa", [][]int{{0, 2}}},
	} {
		if got := pyCompile(c.pattern).FindAll(c.text); !slices.EqualFunc(got, c.want, slices.Equal) {
			t.Errorf("%s: pyCompile(%q).FindAll(%q) = %v, want %v", c.name, c.pattern, c.text, got, c.want)
		}
	}
}

// The consuming form equals Python's \b only when the character inside the
// boundary is always a word character; anything else is code to write.
func TestPyCompileRefusesAnEdgeBoundaryItCannotCheck(t *testing.T) {
	for _, pattern := range []string{`\b\s*x`, `\b(?:x)?`, `x\s*\b`, `\b.x`} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("pyCompile(%q) did not panic", pattern)
				}
			}()
			pyCompile(pattern)
		}()
	}
}

// pyRegexp hands back a plain *regexp.Regexp, which cannot check Python's
// \b; a pattern with \b must go through pyCompile instead. Go's \B knows
// only ASCII too: in Python, a\Bb holds between é and x.
func TestPyRegexpRefusesAWordBoundary(t *testing.T) {
	for _, pattern := range []string{`\bx`, `x\b`, `a\bb`, `a\Bb`, `\Bx`} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("pyRegexp(%q) did not panic", pattern)
				}
			}()
			pyRegexp(pattern)
		}()
	}
}

func TestPyRegexpReadsShorthandLikePython(t *testing.T) {
	// CPython 3.14.5: re.search(r"update\s*=\s*(\S+)", "update\u00a0=\u3000none").group(1) == "none"
	m := pyRegexp(`update\s*=\s*(\S+)`).FindStringSubmatch("update\u00a0=\u3000none")
	if m == nil || m[1] != "none" {
		t.Errorf("got %q, want the capture none", m)
	}
}
