package rules

import (
	"fmt"
	"html"
	"regexp"
	"regexp/syntax"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// The fact rules port Python tests; these read text the way those tests'
// Python did, where Go's own functions read it differently.

// pyCodeLines is the lines of Python's str.splitlines() that do not start
// with "#" after str.lstrip().
func pyCodeLines(text string) []string {
	var out []string
	for _, line := range pySplitlines(text) {
		if !strings.HasPrefix(strings.TrimLeftFunc(line, pyIsSpace), "#") {
			out = append(out, line)
		}
	}
	return out
}

// pySplitlines is str.splitlines(): it breaks at \n, \r, \r\n, \v, \f,
// \x1c-\x1e, \x85, U+2028 and U+2029, and keeps no empty last line.
func pySplitlines(text string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])
		switch r {
		case '\n', '\r', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			lines = append(lines, text[start:i])
			i += size
			if r == '\r' && i < len(text) && text[i] == '\n' {
				i++
			}
			start = i
		default:
			i += size
		}
	}
	if start < len(text) {
		lines = append(lines, text[start:])
	}
	return lines
}

// pyIsSpace is str.isspace() for one character.
func pyIsSpace(r rune) bool {
	return unicode.IsSpace(r) || r >= 0x1c && r <= 0x1f
}

// pySliceFrom is the test's text[i+offset:], where i is the character index
// of the byte offset at (Python's find, -1 when missing): Python counts
// characters, and reads a negative start from the end.
func pySliceFrom(text string, at, offset int) string {
	runes := []rune(text)
	i := -1
	if at >= 0 {
		i = utf8.RuneCountInString(text[:at])
	}
	start := i + offset
	if start < 0 {
		start = max(len(runes)+start, 0)
	}
	return string(runes[min(start, len(runes)):])
}

// pyHasWord is re.search(rf"\b{word}\b", text) with Python's Unicode word
// characters (Go's \b knows only ASCII ones).
func pyHasWord(text, word string) bool {
	for from := 0; ; {
		i := strings.Index(text[from:], word)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(word)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		after, _ := utf8.DecodeRuneInString(text[end:])
		if (start == 0 || !pyWordRune(before)) && (end == len(text) || !pyWordRune(after)) {
			return true
		}
		from = start + 1
	}
}

// pyWordRune is a character of Python's \w for str patterns.
func pyWordRune(r rune) bool {
	return r == '_' || unicode.IsLetter(r) || unicode.IsNumber(r)
}

// pyBoundaryAt is Python's \b at byte offset p of text: a word character on
// exactly one side.
func pyBoundaryAt(text string, p int) bool {
	before, after := false, false
	if p > 0 {
		r, _ := utf8.DecodeLastRuneInString(text[:p])
		before = pyWordRune(r)
	}
	if p < len(text) {
		r, _ := utf8.DecodeRuneInString(text[p:])
		after = pyWordRune(r)
	}
	return before != after
}

// pyStrip is str.strip().
func pyStrip(s string) string {
	return strings.TrimFunc(s, pyIsSpace)
}

// pyDigitsThenBoundary: the text at i starts with Python \d+ followed by a
// word boundary (re's r"\d+\b" there).
func pyDigitsThenBoundary(text string, i int) bool {
	j := i
	for j < len(text) {
		r, size := utf8.DecodeRuneInString(text[j:])
		if !unicode.IsDigit(r) {
			break
		}
		j += size
	}
	return j > i && pyBoundaryAt(text, j)
}

// Python's str classes, for the patterns of the ported tests: Go's \s, \d,
// \w and \b know only ASCII.
const (
	pySpaceClass = `\t\n\v\f\r\x{1c}-\x{1f} \x{85}\p{Zs}\x{2028}\x{2029}`
	pyWordClass  = `\p{L}\p{N}_`
)

// pyPattern is a Python re pattern (str semantics) compiled for Go: \s, \S,
// \d, \D, \w and \W become their Unicode classes (also \s, \d and \w inside
// brackets), \Z becomes \z, and a \b at the start or the end is checked as
// Python checks it. A \b elsewhere, a negated shorthand inside brackets other
// than [\s\S], or an edge \b beside a character that may not be a word
// character is not supported: write the check in code.
//
// Go has no lookbehind, so an edge \b reads one character outside the match:
// with a word character inside the boundary, Python's \b there is "no
// character, or a non-word character, on the outside". The match itself is
// the capture around the pattern.
type pyPattern struct {
	source string         // the Python pattern, for messages
	re     *regexp.Regexp // the pattern; with an edge \b, the outside character and the capture
	after  *regexp.Regexp // with an edge \b: a match that starts after a given character
	edged  bool
}

func pyCompile(pattern string) pyPattern {
	body, lead := strings.CutPrefix(pattern, `\b`)
	body, trail := cutEdgeBoundary(body)
	translated := pyTranslate(body, pattern)
	if !lead && !trail {
		return pyPattern{source: pattern, re: regexp.MustCompile(translated)}
	}
	tree, err := syntax.Parse(translated, syntax.Perl)
	if err != nil {
		panic(fmt.Sprintf("pyCompile: %s: %v", pattern, err))
	}
	if lead && !pyEdgeIsWord(tree, false) || trail && !pyEdgeIsWord(tree, true) {
		panic(`pyCompile: an edge \b beside a character that may not be a word character: ` + pattern)
	}
	const nonWord = "[^" + pyWordClass + "]"
	first, after, end := "", `(?s:.)`, ""
	if lead {
		first, after = `(?:\A|`+nonWord+`)`, nonWord
	}
	if trail {
		end = `(?:` + nonWord + `|\z)`
	}
	return pyPattern{
		source: pattern,
		re:     regexp.MustCompile(first + "(" + translated + ")" + end),
		after:  regexp.MustCompile(after + "(" + translated + ")" + end),
		edged:  true,
	}
}

// cutEdgeBoundary removes a final \b that is not an escaped backslash and b.
func cutEdgeBoundary(pattern string) (string, bool) {
	rest, ok := strings.CutSuffix(pattern, `\b`)
	if !ok || (len(rest)-len(strings.TrimRight(rest, `\`)))%2 == 1 {
		return pattern, false
	}
	return rest, true
}

// pyTranslate rewrites Python's shorthand into Go's syntax; pattern is the
// caller's pattern, for the panics.
func pyTranslate(body, pattern string) string {
	var b strings.Builder
	inClass := false
	for i := 0; i < len(body); i++ {
		c := body[i]
		if !inClass && strings.HasPrefix(body[i:], `[\s\S]`) {
			b.WriteString(`[\s\S]`) // any character, in Go as in Python
			i += len(`[\s\S]`) - 1
			continue
		}
		if c == '\\' && i+1 < len(body) {
			next := body[i+1]
			i++
			b.WriteString(pyEscape(next, inClass, pattern))
			continue
		}
		switch c {
		case '[':
			inClass = true
		case ']':
			inClass = false
		}
		b.WriteByte(c)
	}
	return b.String()
}

// pyEscape is Go's spelling of Python's escape \next, inside or outside
// brackets.
func pyEscape(next byte, inClass bool, pattern string) string {
	switch {
	case next == 'b':
		panic(`pyCompile: \b inside the pattern: ` + pattern)
	case inClass && strings.IndexByte("SDW", next) >= 0:
		panic("pyCompile: a negated class shorthand inside brackets: " + pattern)
	}
	classes := map[byte]string{'s': pySpaceClass, 'd': `\p{Nd}`, 'w': pyWordClass}
	if class, ok := classes[next]; ok {
		if inClass {
			return class
		}
		return "[" + class + "]"
	}
	switch next {
	case 'S':
		return "[^" + pySpaceClass + "]"
	case 'D':
		return `\P{Nd}`
	case 'W':
		return "[^" + pyWordClass + "]"
	case 'Z':
		return `\z`
	}
	return `\` + string(next)
}

// pyEdgeIsWord: every match of re is non-empty, and its first character (its
// last, with last) is one of Python's word characters.
func pyEdgeIsWord(re *syntax.Regexp, last bool) bool {
	word, empty := pyWordEdge(re, last)
	return word && !empty
}

// pyWordEdge: whether the first (last) character of every non-empty match is
// a word character, and whether re can match the empty string.
func pyWordEdge(re *syntax.Regexp, last bool) (word, empty bool) {
	switch re.Op {
	case syntax.OpEmptyMatch, syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText, syntax.OpEndText:
		return true, true
	case syntax.OpLiteral:
		r := re.Rune[0]
		if last {
			r = re.Rune[len(re.Rune)-1]
		}
		return pyWordRune(r) && (re.Flags&syntax.FoldCase == 0 || pyFoldsToWords(r)), false
	case syntax.OpCharClass:
		for i := 0; i < len(re.Rune); i += 2 {
			for r := re.Rune[i]; r <= re.Rune[i+1]; r++ {
				if !pyWordRune(r) {
					return false, false
				}
			}
		}
		return true, false
	case syntax.OpCapture, syntax.OpPlus:
		return pyWordEdge(re.Sub[0], last)
	case syntax.OpStar, syntax.OpQuest:
		word, _ := pyWordEdge(re.Sub[0], last)
		return word, true
	case syntax.OpRepeat:
		word, empty := pyWordEdge(re.Sub[0], last)
		return word, empty || re.Min == 0
	case syntax.OpConcat:
		return pyConcatWordEdge(re.Sub, last)
	case syntax.OpAlternate:
		word, empty := true, false
		for _, sub := range re.Sub {
			w, e := pyWordEdge(sub, last)
			word, empty = word && w, empty || e
		}
		return word, empty
	}
	return false, false // any character, or a Go \b
}

// pyConcatWordEdge reads a sequence from its start (its end, with last): the
// first part that cannot match empty decides, and every part before it must
// also start with a word character when it matches anything.
func pyConcatWordEdge(subs []*syntax.Regexp, last bool) (word, empty bool) {
	word = true
	for i := range subs {
		sub := subs[i]
		if last {
			sub = subs[len(subs)-1-i]
		}
		w, e := pyWordEdge(sub, last)
		word = word && w
		if !e {
			return word, false
		}
	}
	return word, true
}

// pyFoldsToWords: every case variant of r is a word character.
func pyFoldsToWords(r rune) bool {
	for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
		if !pyWordRune(f) {
			return false
		}
	}
	return true
}

// pyRegexp is a Python pattern without \b as a plain regexp. With no \b, Go's
// leftmost-first match is the one Python's backtracking finds, so every
// regexp method answers as the re module would.
func pyRegexp(pattern string) *regexp.Regexp {
	p := pyCompile(pattern)
	if p.edged {
		panic(`pyRegexp: \b needs pyCompile: ` + pattern)
	}
	return p.re
}

// String is the Python pattern.
func (p pyPattern) String() string { return p.source }

// Search is re.search.
func (p pyPattern) Search(text string) bool {
	return p.Find(text) != nil
}

// Find is re.search's match: its span, then its groups' spans, as byte
// offsets (-1 for a group that took no part); nil when there is none.
func (p pyPattern) Find(text string) []int {
	if !p.edged {
		return p.re.FindStringSubmatchIndex(text)
	}
	return p.findFrom(text, 0)
}

// FindAll is re.finditer: each match's span, then its groups' spans, as
// byte offsets (-1 for a group that took no part).
func (p pyPattern) FindAll(text string) [][]int {
	if !p.edged {
		return p.re.FindAllStringSubmatchIndex(text, -1)
	}
	var all [][]int
	for from := 0; ; {
		loc := p.findFrom(text, from)
		if loc == nil {
			return all
		}
		all = append(all, loc)
		from = loc[1] // never empty: pyCompile refuses a body that can be
	}
}

// FindAllStringSubmatch is FindAll as text: each match, then its groups.
func (p pyPattern) FindAllStringSubmatch(text string) [][]string {
	var all [][]string
	for _, loc := range p.FindAll(text) {
		m := make([]string, len(loc)/2)
		for i := range m {
			if loc[2*i] >= 0 {
				m[i] = text[loc[2*i]:loc[2*i+1]]
			}
		}
		all = append(all, m)
	}
	return all
}

// findFrom is, for a pattern with an edge \b, the first match that starts at
// or after byte offset from, as its span and its groups' spans; nil when
// there is none.
func (p pyPattern) findFrom(text string, from int) []int {
	// From the start of the text, \A stands for the missing outside
	// character. Later, the search starts at the character before from, so
	// the outside character is real and ^ still sees what precedes it.
	re, base := p.re, 0
	if from > 0 {
		_, size := utf8.DecodeLastRuneInString(text[:from])
		re, base = p.after, from-size
	}
	loc := re.FindStringSubmatchIndex(text[base:])
	if loc == nil {
		return nil
	}
	loc = loc[2:] // the capture around the pattern is the match
	for i := range loc {
		if loc[i] >= 0 {
			loc[i] += base
		}
	}
	return loc
}

// pyMatches: re.search of each pattern over the file finds a match.
func pyMatches(path string, patterns ...string) factCheck {
	compiled := make([]pyPattern, 0, len(patterns))
	for _, p := range patterns {
		compiled = append(compiled, pyCompile(p))
	}
	return func(files map[string]string) []string {
		var out []string
		for i, p := range compiled {
			if !p.Search(files[path]) {
				out = append(out, fmt.Sprintf("%s must match %s", path, patterns[i]))
			}
		}
		return out
	}
}

// pyNoMatch: re.search of each pattern over the file finds nothing.
func pyNoMatch(path string, patterns ...string) factCheck {
	compiled := make([]pyPattern, 0, len(patterns))
	for _, p := range patterns {
		compiled = append(compiled, pyCompile(p))
	}
	return func(files map[string]string) []string {
		var out []string
		for i, p := range compiled {
			if p.Search(files[path]) {
				out = append(out, fmt.Sprintf("%s must not match %s", path, patterns[i]))
			}
		}
		return out
	}
}

// pyLower is str.lower(): Go's strings.ToLower plus Python's full mappings,
// the dotted capital I (U+0130 -> "i̇") and the final sigma (a capital
// sigma after a cased letter and not before one becomes U+03C2).
func pyLower(s string) string {
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		switch {
		case r == 'İ':
			b.WriteString("i̇")
		case r == 'Σ' && pyFinalSigma(runes, i):
			b.WriteRune('ς')
		default:
			b.WriteRune(unicode.ToLower(r))
		}
	}
	return b.String()
}

// pyFinalSigma is Unicode's Final_Sigma context as Python reads it: a cased
// letter before i and none after, skipping case-ignorable characters.
func pyFinalSigma(runes []rune, i int) bool {
	cased := func(r rune) bool { return unicode.IsUpper(r) || unicode.IsLower(r) || unicode.IsTitle(r) }
	ignorable := func(r rune) bool {
		return unicode.In(r, unicode.Mn, unicode.Me, unicode.Cf, unicode.Lm, unicode.Sk) || strings.ContainsRune("'.:^`·‘’․‧", r)
	}
	j := i - 1
	for j >= 0 && ignorable(runes[j]) {
		j--
	}
	if j < 0 || !cased(runes[j]) {
		return false
	}
	k := i + 1
	for k < len(runes) && ignorable(runes[k]) {
		k++
	}
	return k == len(runes) || !cased(runes[k])
}

// pyInvalidCharrefs is html._invalid_charrefs: numeric references the HTML
// standard maps to another character (Windows-1252 for 0x80-0x9F).
var pyInvalidCharrefs = map[int]rune{
	0x00: 0xfffd,
	0x0D: 0xd,
	0x80: 0x20ac,
	0x81: 0x81,
	0x82: 0x201a,
	0x83: 0x192,
	0x84: 0x201e,
	0x85: 0x2026,
	0x86: 0x2020,
	0x87: 0x2021,
	0x88: 0x2c6,
	0x89: 0x2030,
	0x8A: 0x160,
	0x8B: 0x2039,
	0x8C: 0x152,
	0x8D: 0x8d,
	0x8E: 0x17d,
	0x8F: 0x8f,
	0x90: 0x90,
	0x91: 0x2018,
	0x92: 0x2019,
	0x93: 0x201c,
	0x94: 0x201d,
	0x95: 0x2022,
	0x96: 0x2013,
	0x97: 0x2014,
	0x98: 0x2dc,
	0x99: 0x2122,
	0x9A: 0x161,
	0x9B: 0x203a,
	0x9C: 0x153,
	0x9D: 0x9d,
	0x9E: 0x17e,
	0x9F: 0x178,
}

// pyInvalidCodepoint is html._invalid_codepoints: a numeric reference to one
// of these unescapes to nothing.
func pyInvalidCodepoint(n int) bool {
	switch {
	case 0x1 <= n && n <= 0x8, n == 0xB, 0xE <= n && n <= 0x1F, 0x7F <= n && n <= 0x9F, 0xFDD0 <= n && n <= 0xFDEF:
		return true
	}
	return n&0xFFFE == 0xFFFE && n <= 0x10FFFF
}

var pyCharref = regexp.MustCompile(`&(#[0-9]+;?|#[xX][0-9a-fA-F]+;?|[^\t\n\f <&#;]{1,32};?)`)

// pyUnescape is html.unescape: numeric references as Python maps them
// (invalid code points removed, surrogates and out-of-range ones as U+FFFD),
// named ones by the standard's longest-match rule.
func pyUnescape(s string) string {
	if !strings.Contains(s, "&") {
		return s
	}
	return pyCharref.ReplaceAllStringFunc(s, func(ref string) string {
		body := ref[1:]
		if !strings.HasPrefix(body, "#") {
			return html.UnescapeString(ref)
		}
		digits, base := strings.TrimSuffix(body[1:], ";"), 10
		if digits[0] == 'x' || digits[0] == 'X' {
			digits, base = digits[1:], 16
		}
		n, err := strconv.ParseInt(digits, base, 64)
		if err != nil || n > 0x10FFFF {
			return "\uFFFD"
		}
		num := int(n)
		if r, ok := pyInvalidCharrefs[num]; ok {
			return string(r)
		}
		if 0xD800 <= num && num <= 0xDFFF {
			return "\uFFFD"
		}
		if pyInvalidCodepoint(num) {
			return ""
		}
		return html.UnescapeString("&#x" + strconv.FormatInt(n, 16) + ";") // a plain code point
	})
}
