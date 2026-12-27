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

// CheckVersion reads the answer of `podman --version`. A Podman that failed
// says nothing about its version: it fails, for one, when the runtime directory
// of its user is missing.
func CheckVersion(printed, complaint string, code int) error {
	if code != 0 {
		return Failure("--version", complaint, code)
	}
	version, ok := strings.CutPrefix(printed, "podman version ")
	if !ok || major(version) < oldest {
		return fmt.Errorf("version %d or newer is needed", oldest)
	}
	return nil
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
// says whether it is old and not protected. It returns the tag that keeps it,
// and the names it carries: Podman removes an image with more than one name
// only after the names are gone.
func (r Rules) MayRemoveImage(id, inspected string) (ok bool, keptBy string, names []string) {
	var found []struct {
		ID       string `json:"Id"`
		Created  string
		RepoTags []*string
	}
	if err := json.Unmarshal([]byte(inspected), &found); err != nil || len(found) != 1 {
		return false, "", nil
	}
	image := found[0]
	if named, err := ImageID(image.ID); err != nil || named != id || image.RepoTags == nil || !r.old(readTime(image.Created)) {
		return false, "", nil
	}
	prefix := localName(r.KeepTagPrefix)
	for _, tag := range image.RepoTags {
		if tag == nil || !isTag(*tag) {
			return false, "", nil
		}
		if strings.HasPrefix(localName(*tag), prefix) {
			return false, *tag, nil
		}
		names = append(names, *tag)
	}
	return prefix != "", "", names
}

// AddedName returns the first name that an image carries now and did not carry
// at the look. Such a name belongs to somebody else — a job that pulled the
// image again, or a person who protected it — so no name of that image goes.
func AddedName(seen, carried []string) string {
	for _, name := range carried {
		if !slices.Contains(seen, name) {
			return name
		}
	}
	return ""
}

// LastNameApart parts the names of an image that goes: the others are taken
// away one by one, and the last one stays for Podman to remove along with the
// image. An image without a name has neither.
func LastNameApart(names []string) (others, last []string) {
	at := max(0, len(names)-1)
	return names[:at], names[at:]
}

// Failure is the error of a command of Podman that failed. One that is stopped at
// the time limit has nothing to complain about.
func Failure(command, complaint string, code int) error {
	problem := fmt.Sprintf("`podman %s` failed with %d", command, code)
	if reason := Reason(complaint); reason != "" {
		problem += ": " + reason
	}
	return errors.New(problem)
}

// Reason is what Podman complained about, as one line of the log: the first
// line, and no more than it needs.
func Reason(complaint string) string {
	const most = 200
	line, _, _ := strings.Cut(strings.TrimSpace(complaint), "\n")
	if letters := []rune(strings.TrimSpace(line)); len(letters) > most {
		return string(letters[:most]) + "..."
	}
	return strings.TrimSpace(line)
}

// localName drops the "localhost/" that Podman puts before a tag without a
// registry.
func localName(tag string) string { return strings.TrimPrefix(tag, "localhost/") }

func isTag(tag string) bool {
	const first = "abcdefghijklmnopqrstuvwxyz0123456789"
	return tag != "" && strings.Contains(first, tag[:1]) && strings.Trim(tag, first+"._:/@-") == ""
}
