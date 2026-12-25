// Package homes reads the declaration of the agent homes dotfiles manages.
//
// The package is pure: values in, values out.
package homes

import (
	"errors"
	"fmt"
	"strings"

	"github.com/goccy/go-json"
)

// Declaration is where the homes are declared, below the checkout.
const Declaration = "dump/harness/agent-homes.json"

// Home is one declared agent home.
type Home struct {
	Key string `json:"key"`
	// Folder is directly under the user's home.
	Folder string `json:"folder"`
	Kind   string `json:"kind"`
	// Skills says that the home carries a skills folder.
	Skills *bool `json:"skills"`
}

// Parse reads the declaration, in its order. What cannot be read as one is
// an error and never an empty list: with no homes a tool would write nothing
// and check nothing, without a word.
func Parse(raw []byte) ([]Home, error) {
	var declared struct {
		Homes []Home `json:"homes"`
	}
	if err := json.Unmarshal(raw, &declared); err != nil {
		return nil, err
	}
	if len(declared.Homes) == 0 {
		return nil, errors.New("it needs a non-empty `homes` list")
	}
	seen := map[string]bool{}
	for i, home := range declared.Homes {
		switch {
		case home.Key == "" || home.Skills == nil:
			return nil, fmt.Errorf("homes[%d] needs a key, a folder, a kind and skills", i)
		case !strings.HasPrefix(home.Folder, ".") || strings.Trim(home.Folder, ".") == "" || strings.ContainsAny(home.Folder, `/\:`):
			return nil, fmt.Errorf("homes[%d] needs a hidden folder directly under the user's home", i)
		case home.Kind != Claude && home.Kind != Codex && home.Kind != Gemini:
			return nil, fmt.Errorf("homes[%d] has an unknown kind %q", i, home.Kind)
		case seen[home.Key]:
			return nil, fmt.Errorf("homes[%d] declares %q again", i, home.Key)
		}
		seen[home.Key] = true
	}
	return declared.Homes, nil
}

// Kinds of homes.
const (
	Claude = "claude"
	Codex  = "codex"
	Gemini = "gemini"
)

// Of lists the folders of one kind of home, in the declared order.
func Of(declared []Home, kind string) []string {
	var folders []string
	for _, home := range declared {
		if home.Kind == kind {
			folders = append(folders, home.Folder)
		}
	}
	return folders
}

// Declared lists the folders of one kind of home that a declaration names.
func Declared(raw []byte, kind string) ([]string, error) {
	declared, err := Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", Declaration, err)
	}
	return Of(declared, kind), nil
}

// WithSkills lists the folders that carry skills.
func WithSkills(declared []Home) []string {
	var folders []string
	for _, home := range declared {
		if *home.Skills {
			folders = append(folders, home.Folder)
		}
	}
	return folders
}
