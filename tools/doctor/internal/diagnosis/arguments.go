package diagnosis

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/codexhooks"
)

// What doctor can be asked to do. An empty action is the whole report.
const (
	Help             = "help"
	CodexPluginHooks = codexhooks.Name
	NpmRogue         = "npm-rogue"
	PythonRetired    = "python-retired"
)

// Request is what doctor was asked to do.
type Request struct {
	Action string
	// Source is the checkout this binary should match, and Root the one to
	// report about.
	Source string
	Root   string
}

// ParseArguments reads the command line.
func ParseArguments(args []string) (Request, error) {
	request := Request{Root: "."}
	if len(args) == 2 && args[1] == "--prune" && slices.Contains([]string{NpmRogue, PythonRetired}, args[0]) {
		request.Action = args[0]
		return request, nil
	}
	values := map[string]*string{"--source": &request.Source, "--root": &request.Root, "--only": &request.Action}
	for i := 0; i < len(args); i++ {
		name, value, inline := strings.Cut(args[i], "=")
		target := values[name]
		switch {
		case args[i] == "--help" || args[i] == "-h":
			return Request{Action: Help}, nil
		case target == nil:
			return Request{}, fmt.Errorf("unknown argument %q", args[i])
		case !inline && i+1 == len(args):
			return Request{}, errors.New(name + " needs a value")
		case !inline:
			i++
			value = args[i]
		}
		if name == "--only" && value != CodexPluginHooks {
			return Request{}, fmt.Errorf("--only knows no check %q", value)
		}
		*target = value
	}
	return request, nil
}
