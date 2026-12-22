// Package fake holds in-memory stand-ins for the ports of internal/host.
package fake

import (
	"context"
	"errors"

	"github.com/hironow/dotfiles/tools/skills-doctor/internal/host"
)

// SkillFiles holds files by slash path.
type SkillFiles struct {
	Files  map[string]string
	Unread []host.Unread
	Err    error
}

func (f SkillFiles) Each(ctx context.Context, visit func(host.File)) ([]host.Unread, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for p, data := range f.Files {
		visit(host.File{Path: p, Data: []byte(data)})
	}
	return f.Unread, f.Err
}

// Published holds object ids by owner/name; a repository not in it is not found.
type Published map[string]map[string]bool

func (p Published) Objects(ctx context.Context, repo string) (map[string]bool, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if ids, ok := p[repo]; ok {
		return ids, nil
	}
	return nil, errors.New("repository not found")
}

// Machines holds the skills of each machine by name.
type Machines struct {
	All   []host.Machine
	Files map[string]SkillFiles
	Err   error
}

func (m Machines) List(context.Context) ([]host.Machine, error) { return m.All, m.Err }

func (m Machines) Skills(name string) host.SkillFiles { return m.Files[name] }
