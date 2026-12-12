// Package manifestjson decodes the embedded hook manifest.
package manifestjson

import (
	"fmt"

	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/hookpolicy"
)

func Decode(encoded []byte) ([]hookpolicy.Spec, error) {
	var file struct {
		Hooks []hookpolicy.Spec `json:"hooks"`
	}
	if err := json.Unmarshal(encoded, &file, json.RejectUnknownMembers(true)); err != nil {
		return nil, fmt.Errorf("manifest.json: %w", err)
	}
	for _, spec := range file.Hooks {
		if err := spec.Validate(); err != nil {
			return nil, err
		}
	}
	return file.Hooks, nil
}
