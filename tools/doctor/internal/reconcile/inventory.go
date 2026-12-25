package reconcile

import (
	"fmt"
	"strings"

	"github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
)

// List reads the list a tool printed as JSON. An answer that is no list is an
// error and never an empty one: an empty list would install everything again.
func List[T any](command []string, answer machine.Answer) ([]T, error) {
	var listed []T
	if err := Read(command, answer, &listed); err != nil {
		return nil, err
	}
	if listed == nil {
		return nil, unread(command, "it printed no list")
	}
	return listed, nil
}

// Read reads the JSON a tool printed.
func Read(command []string, answer machine.Answer, into any) error {
	if !answer.Worked() {
		return unread(command, answer.Failure())
	}
	if err := json.Unmarshal([]byte(answer.Stdout), into); err != nil {
		return unread(command, "it printed something else")
	}
	return nil
}

func unread(command []string, why string) error {
	return fmt.Errorf("cannot read `%s` (%s)", strings.Join(command, " "), why)
}
