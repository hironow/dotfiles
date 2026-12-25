package fake

import (
	"encoding/hex"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Podman is a small engine in memory. It answers the commands of a sweep, and
// refuses what the real one refuses without --force.
type Podman struct {
	Containers []Container
	Images     []Image
	// Before runs before each command: the world changes between two looks.
	Before func(command string)
}

// Container is a container of the engine.
type Container struct {
	ID, Image, Status string
	Created           time.Time
}

// Image is an image of the engine.
type Image struct {
	ID      string
	Created time.Time
	Tags    []string
}

// ID makes a full ID out of a letter or two.
func ID(short string) string {
	return strings.Repeat(hex.EncodeToString([]byte(short)), 64)[:64]
}

func (p *Podman) answer(args []string) Answer {
	command := strings.Join(args, " ")
	if p.Before != nil {
		p.Before(command)
	}
	id := args[len(args)-1]
	if len(args) == 3 && args[0] == "untag" {
		return p.untag(args[1], args[2])
	}
	switch strings.TrimSuffix(command, " "+id) {
	case "":
	case "info --format":
		return Answer{Out: `{"host":{"serviceIsRemote":false},"version":{"Version":"5.6.2","APIVersion":"5.6.2"}}`}
	case "ps --all --quiet":
		return Answer{Out: lines(p.Containers, func(c Container) []string { return []string{c.ID} })}
	case "images --quiet":
		// One line for each tag, and one for an image without a tag.
		return Answer{Out: lines(p.Images, func(i Image) []string {
			return slices.Repeat([]string{"sha256:" + i.ID}, max(1, len(i.Tags)))
		})}
	case "container inspect":
		for _, c := range p.Containers {
			if c.ID == id {
				return Answer{Out: fmt.Sprintf(`[{"Id":%q,"Image":%q,"Created":%q,"State":{"Status":%q}}]`,
					c.ID, c.Image, c.Created.Format(time.RFC3339Nano), c.Status)}
			}
		}
	case "image inspect":
		for _, i := range p.Images {
			if i.ID == id {
				tags := []string{}
				for _, tag := range i.Tags {
					tags = append(tags, fmt.Sprintf("%q", tag))
				}
				return Answer{Out: fmt.Sprintf(`[{"Id":%q,"Created":%q,"RepoTags":[%s]}]`,
					i.ID, i.Created.Format(time.RFC3339Nano), strings.Join(tags, ","))}
			}
		}
	case "rm":
		return p.removeContainer(id)
	case "rmi --no-prune":
		return p.removeImage(id)
	}
	if command == "--version" {
		return Answer{Out: "podman version 5.6.2\n"}
	}
	return Answer{Code: 125}
}

func lines[T any](of []T, each func(T) []string) string {
	var out strings.Builder
	for _, item := range of {
		for _, line := range each(item) {
			out.WriteString(line + "\n")
		}
	}
	return out.String()
}

func (p *Podman) removeContainer(id string) Answer {
	at := slices.IndexFunc(p.Containers, func(c Container) bool { return c.ID == id })
	if at < 0 || !slices.Contains([]string{"exited", "stopped", "created"}, p.Containers[at].Status) {
		return Answer{Code: 2}
	}
	p.Containers = slices.Delete(p.Containers, at, at+1)
	return Answer{Out: id + "\n"}
}

// untag takes one name from an image, as `podman untag` does. A name that the
// image does not carry is unknown, whatever else it carries.
func (p *Podman) untag(id, name string) Answer {
	at := slices.IndexFunc(p.Images, func(i Image) bool { return i.ID == id })
	if at < 0 {
		return Answer{Err: "Error: " + id + ": image not known\n", Code: 125}
	}
	tag := slices.Index(p.Images[at].Tags, name)
	if tag < 0 {
		return Answer{Err: "Error: " + name + ": tag not known\n", Code: 125}
	}
	p.Images[at].Tags = slices.Delete(p.Images[at].Tags, tag, tag+1)
	return Answer{}
}

// removeImage refuses an image that a container uses, or that has two tags.
func (p *Podman) removeImage(id string) Answer {
	at := slices.IndexFunc(p.Images, func(i Image) bool { return i.ID == id })
	if at < 0 {
		return Answer{Err: "Error: " + id + ": image not known\n", Code: 125}
	}
	if slices.ContainsFunc(p.Containers, func(c Container) bool { return strings.TrimPrefix(c.Image, "sha256:") == id }) {
		return Answer{Err: "Error: image used by a container: image is in use by a container\n", Code: 2}
	}
	if tags := p.Images[at].Tags; len(tags) > 1 {
		return Answer{Err: fmt.Sprintf("Error: unable to delete image %q by digest with more than one tag (%v): please force removal\n", id, tags), Code: 2}
	}
	p.Images = slices.Delete(p.Images, at, at+1)
	return Answer{}
}
