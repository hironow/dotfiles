// Package podman decides which containers and images of Podman a sweep may
// remove. It reads what Podman printed, and keeps what it cannot read.
package podman

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/goccy/go-json"
)

const (
	hexDigits = "0123456789abcdef"
	oldest    = 5 // the first version whose inspect output this package knows
)

// ImageID reads a full image ID, with or without "sha256:".
func ImageID(text string) (string, error) {
	id := strings.TrimPrefix(text, "sha256:")
	if len(id) != 64 || strings.Trim(id, hexDigits) != "" {
		return "", fmt.Errorf("%q is not a full image ID", text)
	}
	return id, nil
}

// ContainerIDs reads the list of all containers. One line that is no ID makes
// the whole list doubtful.
func ContainerIDs(list string) ([]string, error) {
	ids := strings.Fields(list)
	for _, id := range ids {
		if strings.Trim(id, hexDigits) != "" {
			return nil, fmt.Errorf("%q is not a container ID", id)
		}
	}
	return ids, nil
}

// ImageIDs reads the list of images, each once. A line that is no full ID
// names nothing that could be removed.
func ImageIDs(list string) []string {
	var ids []string
	for _, field := range strings.Fields(list) {
		if id, err := ImageID(field); err == nil {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return slices.Compact(ids)
}

// NewEnough reads what `podman --version` printed.
func NewEnough(printed string) bool {
	version, ok := strings.CutPrefix(printed, "podman version ")
	return ok && major(version) >= oldest
}

// major returns 5 for 5.6.2, and -1 for something else.
func major(version string) int {
	number, _, dotted := strings.Cut(version, ".")
	n, err := strconv.ParseUint(number, 10, 31)
	if !dotted || err != nil {
		return -1
	}
	return int(n)
}

// CheckEngine reads what `podman info --format json` printed: the engine can
// be older than the program.
func CheckEngine(info string) error {
	var engine struct {
		Host struct {
			ServiceIsRemote *bool `json:"serviceIsRemote"`
		} `json:"host"`
		Version struct{ Version, APIVersion string } `json:"version"`
	}
	if err := json.Unmarshal([]byte(info), &engine); err != nil {
		return fmt.Errorf("the engine does not say what it is: %w", err)
	}
	if engine.Host.ServiceIsRemote == nil || major(engine.Version.APIVersion) < 0 {
		return errors.New("the engine does not say what it is")
	}
	if major(engine.Version.Version) < oldest {
		return fmt.Errorf("the engine is version %q, older than %d", engine.Version.Version, oldest)
	}
	return nil
}

// Container is what a sweep needs to know about a container.
type Container struct {
	ID, Image string

	stopped bool
	// created is zero when Podman did not give a time.
	created time.Time
}

// ReadContainer reads what `podman container inspect` printed. Without a sure
// answer nobody knows which image is in use, so it is an error.
func ReadContainer(id, inspected string) (Container, error) {
	var found []struct {
		ID      string `json:"Id"`
		Image   string
		Created *string
		State   struct{ Status string }
	}
	if err := json.Unmarshal([]byte(inspected), &found); err != nil {
		return Container{}, fmt.Errorf("container %s: %w", id, err)
	}
	if len(found) != 1 || found[0].ID != id || found[0].Created == nil {
		return Container{}, fmt.Errorf("container %s: the answer is about something else", id)
	}
	image, err := ImageID(found[0].Image)
	if err != nil {
		return Container{}, fmt.Errorf("container %s: %w", id, err)
	}
	c := Container{ID: id, Image: image, created: readTime(*found[0].Created)}
	switch status := found[0].State.Status; status {
	case "exited", "stopped", "created":
		c.stopped = true
	case "initialized", "running", "paused", "removing", "stopping":
	default:
		return Container{}, fmt.Errorf("container %s: unknown state %q", id, status)
	}
	return c, nil
}

// readTime returns zero for something that is no time.
func readTime(text string) time.Time {
	read, err := time.Parse(time.RFC3339Nano, text)
	if err != nil {
		return time.Time{}
	}
	return read
}

// Rules say what is old, and which images stay in any case.
type Rules struct {
	Cutoff time.Time
	// KeepTagPrefix starts the tags that protect an image.
	KeepTagPrefix string
}

func (r Rules) old(created time.Time) bool {
	return !created.IsZero() && created.Before(r.Cutoff)
}

// Removable picks the containers that are stopped and old. Podman itself
// refuses to remove one that was started since.
func (r Rules) Removable(containers []Container) (ids []string) {
	for _, c := range containers {
		if c.stopped && r.old(c.created) {
			ids = append(ids, c.ID)
		}
	}
	return ids
}

// InUse says whether one of all the containers uses the image.
func InUse(containers []Container, image string) bool {
	return slices.ContainsFunc(containers, func(c Container) bool { return c.Image == image })
}

// MayRemoveImage reads what `podman image inspect` printed about an image, and
// says whether it is old and not protected. It returns the tag that keeps it.
func (r Rules) MayRemoveImage(id, inspected string) (ok bool, keptBy string) {
	var found []struct {
		ID       string `json:"Id"`
		Created  string
		RepoTags []*string
	}
	if err := json.Unmarshal([]byte(inspected), &found); err != nil || len(found) != 1 {
		return false, ""
	}
	image := found[0]
	if named, err := ImageID(image.ID); err != nil || named != id || image.RepoTags == nil || !r.old(readTime(image.Created)) {
		return false, ""
	}
	prefix := localName(r.KeepTagPrefix)
	for _, tag := range image.RepoTags {
		if tag == nil || !isTag(*tag) {
			return false, ""
		}
		if strings.HasPrefix(localName(*tag), prefix) {
			return false, *tag
		}
	}
	return prefix != "", ""
}

// localName drops the "localhost/" that Podman puts before a tag without a
// registry.
func localName(tag string) string { return strings.TrimPrefix(tag, "localhost/") }

func isTag(tag string) bool {
	const first = "abcdefghijklmnopqrstuvwxyz0123456789"
	return tag != "" && strings.Contains(first, tag[:1]) && strings.Trim(tag, first+"._:/@-") == ""
}
