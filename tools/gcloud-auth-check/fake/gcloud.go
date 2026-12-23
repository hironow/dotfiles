// Package fake holds a gcloud that answers from memory.
package fake

import (
	"errors"
	"strings"
)

// Gcloud maps a command line, up to its first flag, to what it prints. A
// command that it does not know fails, as one does whose login has expired.
type Gcloud map[string]string

// Read returns the recorded answer.
func (g Gcloud) Read(args []string) ([]byte, error) {
	command, _, _ := strings.Cut(strings.Join(args, " "), " --")
	if out, ok := g[command]; ok {
		return []byte(out), nil
	}
	return nil, errors.New("reauthentication failed")
}
