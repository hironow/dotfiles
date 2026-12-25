// Package registrationfile holds a harness's registration file as a value:
// Claude's settings.json or Codex's hooks.json. It reads the hook groups,
// replaces them, and leaves every other member as its author wrote it, in
// its place.
package registrationfile

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"github.com/goccy/go-json/jsontext"
)

// File is a registration file: a JSON object, its members in their order.
type File struct {
	members []member
	hooks   Hooks
}

type member struct {
	name string
	text jsontext.Value
}

// Hooks is the value of the member hooks: the events in their order.
type Hooks []Event

// Event is one hook event and its groups.
type Event struct {
	Name   string
	Groups []Group
}

// Group is one hook group: when it applies, and what it runs.
type Group struct {
	// Matcher is the matcher's canonical JSON, and null when there is none.
	Matcher  string
	Handlers []Handler

	text    jsontext.Value
	meaning string
}

// Handler is one command of a group, with what decides whose it is.
type Handler struct {
	Type    string // empty when it is missing, or no string
	Command string
	Args    []string
	HasArgs bool
	// Members are the names of everything the handler holds.
	Members []string
}

const hooksName = "hooks"

// Parse reads a registration file. No bytes at all (nil) are a file that is
// not there, which reads as an empty object. A member that is there twice is
// refused at every depth: which of the two a program takes is its own choice,
// so writing the file back could change what it means.
func Parse(raw []byte) (File, error) {
	if raw == nil {
		return File{}, nil
	}
	text := jsontext.Value(raw).Clone()
	if _, err := canonicalOf(text); err != nil {
		return File{}, fmt.Errorf("invalid JSON: %w", err)
	}
	members, ok := objectOf(text)
	if !ok {
		return File{}, errors.New("must be a JSON object")
	}
	file := File{members: members}
	value := file.hooksText()
	if value == nil {
		return file, nil
	}
	hooks, err := parseHooks(value)
	if err != nil {
		return File{}, err
	}
	file.hooks = hooks
	return file, nil
}

// ParseHooks reads the value of the member hooks alone.
func ParseHooks(raw []byte) (Hooks, error) {
	text := jsontext.Value(raw).Clone()
	if _, err := canonicalOf(text); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	return parseHooks(text)
}

// Hooks is the file's hooks, empty when it has none.
func (f File) Hooks() Hooks { return f.hooks }

// WithHooks is the file with other hooks, in the place of the old ones, or
// last when it had none. With no event at all it has no member hooks.
func (f File) WithHooks(hooks Hooks) File {
	if len(hooks) == 0 {
		return File{members: f.others()}
	}
	return f.withHooksText(hooks.text(), hooks)
}

// WithHooksOf is the file with the hooks of another one, written as they are
// there: also none, or an empty object.
func (f File) WithHooksOf(other File) File {
	text := other.hooksText()
	if text == nil {
		return File{members: f.others()}
	}
	return f.withHooksText(text, other.hooks)
}

func (f File) withHooksText(text jsontext.Value, hooks Hooks) File {
	members := slices.Clone(f.members)
	at := slices.IndexFunc(members, isHooks)
	if at < 0 {
		return File{members: append(members, member{hooksName, text}), hooks: hooks}
	}
	members[at].text = text
	return File{members: members, hooks: hooks}
}

func (f File) others() []member { return slices.DeleteFunc(slices.Clone(f.members), isHooks) }

func isHooks(m member) bool { return m.name == hooksName }

// Bytes is the file as sync writes it: two spaces of indentation, and a
// newline at the end.
func (f File) Bytes() []byte {
	text := objectText(f.members)
	must(0, text.Indent(jsontext.WithIndent("  ")))
	return append(text, '\n')
}

// Equal reports whether two files mean the same: neither the order of the
// members nor the spelling of a value counts, and the order of a list does.
func (f File) Equal(other File) bool {
	return canonical(objectText(f.members)) == canonical(objectText(other.members))
}

// SameHooks reports whether two files have the same hooks. A file with no
// hooks and one with empty hooks are not the same.
func (f File) SameHooks(other File) bool {
	mine, theirs := f.hooksText(), other.hooksText()
	if mine == nil || theirs == nil {
		return mine == nil && theirs == nil
	}
	return canonical(mine) == canonical(theirs)
}

// hooksText is the value of the member hooks, or nil when there is none.
func (f File) hooksText() jsontext.Value {
	for _, m := range f.members {
		if isHooks(m) {
			return m.text
		}
	}
	return nil
}

// Of is the event's groups.
func (h Hooks) Of(event string) []Group {
	for _, e := range h {
		if e.Name == event {
			return e.Groups
		}
	}
	return nil
}

// With is the hooks with other groups for one event: in its place, or last
// when it is new.
func (h Hooks) With(event string, groups []Group) Hooks {
	changed := slices.Clone(h)
	for i := range changed {
		if changed[i].Name == event {
			changed[i].Groups = groups
			return changed
		}
	}
	return append(changed, Event{event, groups})
}

// Without is the hooks without one event.
func (h Hooks) Without(event string) Hooks {
	return slices.DeleteFunc(slices.Clone(h), func(e Event) bool { return e.Name == event })
}

// Equal reports whether both hold the same events, in any order, with the
// same groups in the same order.
func (h Hooks) Equal(other Hooks) bool {
	return canonical(h.text()) == canonical(other.text())
}

func (h Hooks) text() jsontext.Value {
	events := make([]member, 0, len(h))
	for _, e := range h {
		groups := jsontext.Value("[")
		for i, g := range e.Groups {
			if i > 0 {
				groups = append(groups, ',')
			}
			groups = append(groups, g.text...)
		}
		events = append(events, member{e.Name, append(groups, ']')})
	}
	return objectText(events)
}

// Equal reports whether two groups declare the same.
func (g Group) Equal(other Group) bool { return g.meaning == other.meaning }

// Emptied is the group with no handlers, and everything else as it is.
func (g Group) Emptied() Group {
	members, _ := objectOf(g.text)
	members = slices.DeleteFunc(members, func(m member) bool { return m.name == hooksName })
	text := objectText(append(members, member{hooksName, jsontext.Value("[]")}))
	return Group{Matcher: g.Matcher, text: text, meaning: canonical(text)}
}

func parseHooks(text jsontext.Value) (Hooks, error) {
	events, ok := objectOf(text)
	if !ok {
		return nil, errors.New("hooks must be an object")
	}
	hooks := make(Hooks, 0, len(events))
	for _, event := range events {
		groups, ok := listOfObjects(event.text)
		if !ok {
			return nil, fmt.Errorf("hooks.%s must be a list of objects", event.name)
		}
		parsed := Event{Name: event.name}
		for _, group := range groups {
			g, err := parseGroup(event.name, group)
			if err != nil {
				return nil, err
			}
			parsed.Groups = append(parsed.Groups, g)
		}
		hooks = append(hooks, parsed)
	}
	return hooks, nil
}

func parseGroup(event string, text jsontext.Value) (Group, error) {
	members, _ := objectOf(text)
	group := Group{Matcher: "null", text: text, meaning: canonical(text)}
	for _, m := range members {
		switch m.name {
		case "matcher":
			group.Matcher = canonical(m.text)
		case hooksName:
			handlers, ok := listOfObjects(m.text)
			if !ok {
				return Group{}, fmt.Errorf("each block of hooks.%s must hold a list of objects", event)
			}
			for _, handler := range handlers {
				h, err := parseHandler(event, handler)
				if err != nil {
					return Group{}, err
				}
				group.Handlers = append(group.Handlers, h)
			}
		}
	}
	return group, nil
}

func parseHandler(event string, text jsontext.Value) (Handler, error) {
	members, _ := objectOf(text)
	var handler Handler
	for _, m := range members {
		handler.Members = append(handler.Members, m.name)
		switch m.name {
		case "type":
			handler.Type, _ = stringOf(m.text)
		case "command":
			command, ok := stringOf(m.text)
			if !ok {
				return Handler{}, fmt.Errorf("a command in hooks.%s must be a string", event)
			}
			handler.Command = command
		case "args":
			args, ok := listOfStrings(m.text)
			if !ok {
				return Handler{}, fmt.Errorf("args in hooks.%s must be a list of strings", event)
			}
			handler.Args, handler.HasArgs = args, true
		}
	}
	return handler, nil
}

// objectOf is the members of an object in their order, or false for another
// value. Parse checked the text, so reading it again cannot fail.
func objectOf(text jsontext.Value) ([]member, bool) {
	if text.Kind() != jsontext.KindBeginObject {
		return nil, false
	}
	var members []member
	read := jsontext.NewDecoder(bytes.NewReader(text))
	must(read.ReadToken())
	for read.PeekKind() != jsontext.KindEndObject {
		name := must(read.ReadToken()).String()
		members = append(members, member{name, must(read.ReadValue()).Clone()})
	}
	return members, true
}

func listOfObjects(text jsontext.Value) ([]jsontext.Value, bool) {
	list, ok := listOf(text)
	if !ok || slices.ContainsFunc(list, func(v jsontext.Value) bool { return v.Kind() != jsontext.KindBeginObject }) {
		return nil, false
	}
	return list, true
}

func listOfStrings(text jsontext.Value) ([]string, bool) {
	list, ok := listOf(text)
	if !ok {
		return nil, false
	}
	texts := make([]string, 0, len(list))
	for _, value := range list {
		text, ok := stringOf(value)
		if !ok {
			return nil, false
		}
		texts = append(texts, text)
	}
	return texts, true
}

func listOf(text jsontext.Value) ([]jsontext.Value, bool) {
	if text.Kind() != jsontext.KindBeginArray {
		return nil, false
	}
	var list []jsontext.Value
	read := jsontext.NewDecoder(bytes.NewReader(text))
	must(read.ReadToken())
	for read.PeekKind() != jsontext.KindEndArray {
		list = append(list, must(read.ReadValue()).Clone())
	}
	return list, true
}

func stringOf(text jsontext.Value) (string, bool) {
	if text.Kind() != jsontext.KindString {
		return "", false
	}
	return must(jsontext.NewDecoder(bytes.NewReader(text)).ReadToken()).String(), true
}

func objectText(members []member) jsontext.Value {
	text := jsontext.Value("{")
	for i, m := range members {
		if i > 0 {
			text = append(text, ',')
		}
		text = append(must(jsontext.AppendQuote(text, m.name)), ':')
		text = append(text, m.text...)
	}
	return append(text, '}')
}

// canonicalOf is one text for every spelling of a value (RFC 8785), but for
// integers: a double cannot hold them all, so each keeps its own digits.
func canonicalOf(text jsontext.Value) (string, error) {
	text = text.Clone()
	err := text.Canonicalize(jsontext.CanonicalizeRawInts(false))
	return string(text), err
}

func canonical(text jsontext.Value) string { return must(canonicalOf(text)) }

// must takes the value of a step on text that was read, or built, as valid
// JSON, so a failure is a fault of this package.
func must[T any](value T, err error) T {
	if err != nil {
		panic(fmt.Sprintf("registrationfile: %v", err))
	}
	return value
}
