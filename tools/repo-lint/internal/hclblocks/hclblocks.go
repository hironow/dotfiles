// Package hclblocks reads the block structure of an HCL file: its blocks, their
// labels, and the source text of each attribute. It evaluates nothing. A file
// it cannot read is an error, because a gate that skips part of a file reports
// a clean scan. (yq's HCL reader merges repeated blocks into one, so it hides
// all but the last of them.)
package hclblocks

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// Body is what stands between a block's braces, or a whole file.
type Body struct {
	// Attributes maps a name to its expression as written, without comments.
	Attributes map[string]string
	Blocks     []Block
}

// Block is `kind "label" { ... }`.
type Block struct {
	Kind   string
	Labels []string
	Body   Body
}

// Children is the bodies of the direct child blocks of one of the kinds.
func (b Body) Children(kinds ...string) []Body {
	var out []Body
	for _, block := range b.Blocks {
		if slices.Contains(kinds, block.Kind) {
			out = append(out, block.Body)
		}
	}
	return out
}

// Parse reads a file with LF line ends.
func Parse(text string) (Body, error) {
	p := &parser{text: text}
	return p.body("", 0)
}

type parser struct {
	text string
	pos  int
}

func (p *parser) line() int { return 1 + strings.Count(p.text[:p.pos], "\n") }

func (p *parser) atEnd() bool { return p.pos == len(p.text) }

func (p *parser) at(prefix string) bool { return strings.HasPrefix(p.text[p.pos:], prefix) }

func failure(line int, format string, args ...any) error {
	return fmt.Errorf("line %d: %s", line, fmt.Sprintf(format, args...))
}

// body reads items up to the brace that closes the block opened on the line,
// or up to the end of the file when block is "".
func (p *parser) body(block string, opened int) (Body, error) {
	body := Body{Attributes: map[string]string{}}
	for {
		if err := p.skipBlank("\n"); err != nil {
			return body, err
		}
		switch {
		case p.atEnd() && block == "":
			return body, nil
		case p.atEnd():
			return body, failure(opened, "the block %s is not closed", block)
		case p.at("}") && block == "":
			return body, failure(p.line(), "unexpected }")
		case p.at("}"):
			p.pos++
			return body, nil
		}
		if err := p.item(&body); err != nil {
			return body, err
		}
	}
}

// item reads one attribute or one block into the body.
func (p *parser) item(body *Body) error {
	line := p.line()
	name := p.name()
	if name == "" {
		return failure(line, "expected a name")
	}
	if err := p.skipBlank(""); err != nil {
		return err
	}
	if p.at("=") {
		p.pos++
		value, err := p.expression()
		if err != nil {
			return err
		}
		if value == "" {
			return failure(line, "%s has no value", name)
		}
		if _, repeated := body.Attributes[name]; !repeated {
			body.Attributes[name] = value
		}
		return nil
	}
	labels, err := p.labels()
	if err != nil {
		return err
	}
	if !p.at("{") {
		return failure(line, "expected { after the labels of %s", name)
	}
	p.pos++
	inner, err := p.body(name, line)
	if err != nil {
		return err
	}
	body.Blocks = append(body.Blocks, Block{Kind: name, Labels: labels, Body: inner})
	if err := p.skipBlank(""); err != nil {
		return err
	}
	if !p.atEnd() && !p.at("\n") && !p.at("}") {
		return failure(p.line(), "expected the end of the line after the block %s", name)
	}
	return nil
}

func (p *parser) labels() ([]string, error) {
	var labels []string
	for {
		if err := p.skipBlank(""); err != nil {
			return nil, err
		}
		label := p.name()
		if p.at(`"`) && label == "" {
			quoted, err := p.quoted()
			if err != nil {
				return nil, err
			}
			label = quoted[1 : len(quoted)-1]
		}
		if label == "" {
			return labels, nil
		}
		labels = append(labels, label)
	}
}

// name reads an identifier, or "" when none starts here.
func (p *parser) name() string {
	rest := p.text[p.pos:]
	inside := false
	length := strings.IndexFunc(rest, func(r rune) bool {
		ends := !nameRune(r, inside)
		inside = true
		return ends
	})
	if length < 0 {
		length = len(rest)
	}
	p.pos += length
	return rest[:length]
}

// nameRune follows HCL, whose identifiers are Unicode's plus the dash.
func nameRune(r rune, inside bool) bool {
	if r == '_' || unicode.In(r, unicode.L, unicode.Nl) {
		return true
	}
	return inside && (r == '-' || unicode.In(r, unicode.Mn, unicode.Mc, unicode.Nd, unicode.Pc))
}

// skipBlank skips spaces, tabs, comments and the extra characters given.
func (p *parser) skipBlank(extra string) error {
	for !p.atEnd() {
		comment, err := p.skipComment()
		if err != nil {
			return err
		}
		if comment {
			continue
		}
		if !strings.Contains(" \t"+extra, p.text[p.pos:p.pos+1]) {
			return nil
		}
		p.pos++
	}
	return nil
}

// skipComment skips the comment that starts here, and says whether one did. A
// line comment ends before its line end.
func (p *parser) skipComment() (bool, error) {
	switch {
	case p.at("#"), p.at("//"):
		p.pos += len(untilLineEnd(p.text[p.pos:]))
		return true, nil
	case p.at("/*"):
		body, _, closed := strings.Cut(p.text[p.pos+len("/*"):], "*/")
		if !closed {
			return false, failure(p.line(), "the comment is not closed")
		}
		p.pos += len("/*") + len(body) + len("*/")
		return true, nil
	}
	return false, nil
}

func untilLineEnd(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	return line
}

// expression reads an attribute's value: up to the line end, or to the brace
// that closes a one-line block, outside every bracket.
func (p *parser) expression() (string, error) {
	opened := p.line()
	unclosed := failure(opened, "the expression is not closed")
	var out strings.Builder
	var closers []byte
	for !p.atEnd() {
		if comment, err := p.skipComment(); err != nil {
			return "", err
		} else if comment {
			continue
		}
		c := p.text[p.pos]
		if len(closers) == 0 && (c == '\n' || c == '}') {
			break
		}
		switch c {
		case '"', '<':
			part, err := p.opaque()
			if err != nil {
				return "", err
			}
			out.WriteString(part)
			continue
		case '(':
			closers = append(closers, ')')
		case '[':
			closers = append(closers, ']')
		case '{':
			closers = append(closers, '}')
		case ')', ']', '}':
			if len(closers) == 0 || closers[len(closers)-1] != c {
				return "", unclosed
			}
			closers = closers[:len(closers)-1]
		}
		out.WriteByte(c)
		p.pos++
	}
	if len(closers) > 0 {
		return "", unclosed
	}
	return strings.TrimSpace(out.String()), nil
}

// opaque reads a quoted string or a heredoc, whose brackets and comment marks
// are text. A < that opens no heredoc is itself.
func (p *parser) opaque() (string, error) {
	if p.at(`"`) {
		return p.quoted()
	}
	start, line := p.pos, p.line()
	p.pos++
	if !p.at("<") {
		return "<", nil
	}
	p.pos++
	if p.at("-") {
		p.pos++
	}
	terminator := p.name()
	if terminator == "" {
		return p.text[start:p.pos], nil
	}
	for {
		p.pos += len(untilLineEnd(p.text[p.pos:]))
		if p.atEnd() {
			return "", failure(line, "the heredoc is not closed")
		}
		p.pos++
		if text := untilLineEnd(p.text[p.pos:]); strings.TrimSpace(text) == terminator {
			p.pos += len(text)
			return p.text[start:p.pos], nil
		}
	}
}

// quoted reads the string that starts here, quotes included.
func (p *parser) quoted() (string, error) {
	length := stringLength(p.text[p.pos:])
	if length == 0 {
		return "", failure(p.line(), "the string is not closed")
	}
	start := p.pos
	p.pos += length
	return p.text[start:p.pos], nil
}

// stringLength is the length of the quoted string that text starts with, or 0
// when it does not end on its line. Quotes nest inside ${...} and %{...}.
func stringLength(text string) int {
	for i := 1; i < len(text); {
		rest := text[i:]
		switch {
		case rest[0] == '"':
			return i + 1
		case rest[0] == '\n':
			return 0
		case rest[0] == '\\':
			i += 2
		case strings.HasPrefix(rest, "$${"), strings.HasPrefix(rest, "%%{"):
			i += 3
		case strings.HasPrefix(rest, "${"), strings.HasPrefix(rest, "%{"):
			length := templateLength(rest)
			if length == 0 {
				return 0
			}
			i += length
		default:
			i++
		}
	}
	return 0
}

// templateLength is the length of the ${...} or %{...} that text starts with,
// or 0 when it is not closed.
func templateLength(text string) int {
	depth := 0
	for i := 1; i < len(text); {
		switch text[i] {
		case '"':
			length := stringLength(text[i:])
			if length == 0 {
				return 0
			}
			i += length
			continue
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return 0
}
