// Package rtkjson applies RTK policy edits without decoding unrelated JSON values.
package rtkjson

import (
	"bytes"

	"github.com/goccy/go-json/jsontext"
	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/rtkpolicy"
)

// IsObject reports whether a JSON text's value is an object.
func IsObject(text []byte) bool {
	text = bytes.TrimLeft(text, " \t\r\n")
	return len(text) > 0 && text[0] == '{'
}

type object map[string]jsontext.Value

type answer struct {
	root, output, updated object
}

func decode(raw jsontext.Value) (answer, rtkpolicy.Rewrite, bool) {
	root, ok := objectOf(raw)
	if !ok {
		return answer{}, rtkpolicy.Rewrite{}, false
	}
	output, ok := objectOf(root["hookSpecificOutput"])
	if !ok {
		return answer{}, rtkpolicy.Rewrite{}, false
	}
	updated, ok := objectOf(output["updatedInput"])
	if !ok {
		return answer{}, rtkpolicy.Rewrite{}, false
	}
	command, present := stringOf(updated["command"])
	_, event := output["hookEventName"]
	return answer{root, output, updated}, rtkpolicy.Rewrite{Command: command, HasCommand: present, HasEvent: event}, true
}

func Claude(raw jsontext.Value, cwd, miseLauncher string) (jsontext.Value, bool) {
	a, fields, ok := decode(raw)
	if !ok {
		return nil, false
	}
	return a.render(rtkpolicy.Claude(fields, cwd, miseLauncher))
}

func Codex(raw jsontext.Value, launcher string) (jsontext.Value, bool) {
	a, fields, ok := decode(raw)
	if !ok {
		return nil, false
	}
	return a.render(rtkpolicy.Codex(fields, launcher))
}

func (a answer) render(edit rtkpolicy.Edit, keep bool) (jsontext.Value, bool) {
	if !keep {
		return nil, false
	}
	if edit.Command != "" {
		a.updated["command"] = stringValue(edit.Command)
	}
	if edit.UpdatedInputOnly {
		event := a.output["hookEventName"]
		if edit.DefaultEvent != "" {
			event = stringValue(edit.DefaultEvent)
		}
		a.root = object{}
		a.output = object{"hookEventName": event}
	}
	a.output["updatedInput"] = mustMarshal(a.updated)
	a.root["hookSpecificOutput"] = mustMarshal(a.output)
	return marshal(a.root)
}

// objectOf reads a JSON value as an object, or ok=false.
func objectOf(value jsontext.Value) (object, bool) {
	if value.Kind() != '{' {
		return nil, false
	}
	var members object
	if err := json.Unmarshal(value, &members); err != nil {
		return nil, false
	}
	return members, true
}

// stringOf reads a JSON value as a string, or ok=false.
func stringOf(value jsontext.Value) (string, bool) {
	if value.Kind() != '"' {
		return "", false
	}
	var text string
	if err := json.Unmarshal(value, &text); err != nil {
		return "", false
	}
	return text, true
}

func stringValue(text string) jsontext.Value {
	return mustMarshal(text)
}

func mustMarshal(v any) jsontext.Value {
	value, ok := marshal(v)
	if !ok {
		panic("rtkjson: cannot write a JSON value") // only maps of JSON values and strings get here
	}
	return value
}

func marshal(v any) (jsontext.Value, bool) {
	data, err := json.Marshal(v, json.Deterministic(true))
	if err != nil {
		return nil, false
	}
	return jsontext.Value(data), true
}
