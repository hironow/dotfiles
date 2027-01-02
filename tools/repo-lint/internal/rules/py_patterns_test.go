package rules

import (
	"slices"
	"testing"
)

func TestPySliceFromFirstCharacter(t *testing.T) {
	if got := pySliceFrom("café", 0, 0); got != "café" {
		t.Errorf("slice from first character = %q, want café", got)
	}
}

// A negative start counts characters back from the end, and stops at the
// first one: Python's text[-n:] never reaches behind the string.
func TestPySliceFromCountsBackFromTheEnd(t *testing.T) {
	if got := pySliceFrom("café", -1, -2); got != "afé" {
		t.Errorf("the last three characters = %q, want afé", got)
	}
	if got := pySliceFrom("café", -1, -9); got != "café" {
		t.Errorf("more characters than there are = %q, want café", got)
	}
}

func TestPyHasWordRejectsSuffixOfWord(t *testing.T) {
	if pyHasWord("écat", "cat") {
		t.Error("cat matched inside écat")
	}
}

func TestPyHasWordRejectsPrefixOfWord(t *testing.T) {
	if pyHasWord("cats", "cat") {
		t.Error("cat matched at the start of cats")
	}
}

func TestPyDigitsThenBoundaryRequiresADigit(t *testing.T) {
	if pyDigitsThenBoundary("word", 0) {
		t.Error("word boundary without digits matched")
	}
}

func TestPyCompileRejectsUnsupportedPatterns(t *testing.T) {
	for _, c := range []struct{ name, pattern string }{
		{"negated shorthand in class", `[\S]`},
		{"nonword alternative", `\b(?:ok|!)`},
		{"range ending in punctuation", `\b[0-:]`},
		{"possibly empty alternative", `\b(?:left|x{0,2})`},
	} {
		t.Run(c.name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Errorf("pyCompile(%q) accepted an unsupported pattern", c.pattern)
				}
			}()
			pyCompile(c.pattern)
		})
	}
}

func TestPyPatternCapturesCaseSensitiveWords(t *testing.T) {
	// Greek capital iota is a word character, even though one of its
	// case variants (the combining ypogegrammeni) is not.
	p := pyCompile(`\b(Ι[a-c])\b`)
	got := p.FindAllStringSubmatch("Ιa Ιc")
	want := [][]string{{"Ιa", "Ιa"}, {"Ιc", "Ιc"}}
	if !slices.EqualFunc(got, want, slices.Equal) {
		t.Errorf("submatches = %q, want %q", got, want)
	}
}

func TestPyFoldsToWordsIncludesCombiningVariant(t *testing.T) {
	if pyFoldsToWords('Ι') {
		t.Error("case folding iota includes a nonword combining mark")
	}
}

func TestPyUnescapeNumericReferenceLimits(t *testing.T) {
	for _, c := range []struct{ ref, want string }{
		{"&#x10ffff;", ""},          // Last code point, a noncharacter.
		{"&#x100000020;", "\uFFFD"}, // Out of range, not a space.
	} {
		if got := newHTMLReferences().pyUnescape(c.ref); got != c.want {
			t.Errorf("pyUnescape(%q) = %q, want %q", c.ref, got, c.want)
		}
	}
}
