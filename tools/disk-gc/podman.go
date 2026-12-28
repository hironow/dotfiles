package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/hironow/dotfiles/tools/disk-gc/internal/folders"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/podman"
	"github.com/hironow/dotfiles/tools/disk-gc/internal/runner"
)

// podmanLimit is the time that one call of Podman gets.
const podmanLimit = 5 * time.Minute

// podman removes old stopped containers, and old images that no container uses
// and no tag protects. It never prunes, and never forces: what a job took since
// the last look, Podman itself refuses to remove.
func (s *runnerSweep) podman() {
	if !s.Has("podman") {
		s.say("podman: not installed")
		return
	}
	if err := podman.CheckVersion(s.ask("--version")); err != nil {
		s.say("podman: %v; everything stays", err)
		return
	}
	if err := podman.CheckEngine(s.askPodman("info", "--format", "json")); err != nil {
		s.say("podman: %v; everything stays", err)
		return
	}
	rules := podman.Rules{Cutoff: s.now.Add(-s.settings.Retention), KeepTagPrefix: s.settings.KeepTagPrefix}
	if err := s.podmanContainers(rules); err != nil {
		s.say("podman: %v; every image stays", err)
		return
	}
	list, _, code := s.ask("images", "--quiet", "--no-trunc")
	if code != 0 {
		s.say("podman: cannot list the images; every image stays")
		return
	}
	for _, id := range podman.ImageIDs(list) {
		if err := s.podmanImage(rules, id); err != nil {
			s.say("podman: %v; the other images stay", err)
			return
		}
	}
}

// ask puts one question to Podman. After its time the hook asks none, because
// each can take as long as podmanLimit. That is no answer, as from a Podman that
// failed, and without an answer everything stays.
func (s *runnerSweep) ask(args ...string) (out, problem string, code int) {
	if !s.inTime() {
		return "", "out of time", -1
	}
	return s.Output(podmanLimit, "podman", args...)
}

// askPodman returns what Podman printed, or nothing if it failed: what it printed
// before an error is no answer.
func (s *runnerSweep) askPodman(args ...string) string {
	out, _, code := s.ask(args...)
	if code != 0 {
		return ""
	}
	return out
}

// containers reads every container. Without one of them nobody knows which
// images are in use.
func (s *runnerSweep) containers() (containers []podman.Container, err error) {
	list, _, code := s.ask("ps", "--all", "--quiet", "--no-trunc")
	if code != 0 {
		return nil, errors.New("cannot list the containers")
	}
	ids, err := podman.ContainerIDs(list)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		inspected, problem, code := s.ask("container", "inspect", id)
		if code != 0 {
			return nil, fmt.Errorf("container %s: %w", id, podman.Failure("container inspect", problem, code))
		}
		container, err := podman.ReadContainer(id, inspected)
		if err != nil {
			return nil, err
		}
		containers = append(containers, container)
	}
	return containers, nil
}

func (s *runnerSweep) podmanContainers(rules podman.Rules) error {
	containers, err := s.containers()
	if err != nil {
		return err
	}
	for _, id := range rules.Removable(containers) {
		if s.inTime() && s.podmanMayGoOn() {
			s.podmanRemove("container", id, "rm", id)
		}
	}
	return nil
}

// podmanImage looks at the image twice. The second look comes after the last
// wait and directly before the first change, so that a container, or a name,
// that appeared in between still keeps the image.
func (s *runnerSweep) podmanImage(rules podman.Rules, id string) error {
	seen, ok := s.mayRemoveImage(rules, id)
	if !ok {
		return nil
	}
	if !s.podmanMayGoOn() {
		return nil
	}
	containers, err := s.containers()
	if err != nil {
		return err
	}
	carried, ok := s.mayRemoveImage(rules, id)
	if podman.InUse(containers, id) || !ok {
		return nil
	}
	if added := podman.AddedName(seen, carried); added != "" {
		s.say("podman: image %s stays: it carries the name %s, which the look did not see", id, added)
		return nil
	}
	if s.inTime() {
		s.removeImage(id, carried)
	}
	return nil
}

// removeImage takes every name but the last away, one by one, and then removes
// the image by its ID, which takes the last name along. --force would take the
// containers that use it along as well. Without it Podman is the last guard
// against what happened since the last look: it refuses an image that a
// container uses, and one that carries two names. An image without a name of
// its own would lose the second of these to a tag that has just appeared.
func (s *runnerSweep) removeImage(id string, names []string) {
	if s.settings.DryRun {
		s.say("DRY-RUN: podman: would remove image %s, names %q", id, names)
		return
	}
	others, last := podman.LastNameApart(names)
	for _, name := range others {
		if _, problem, code := s.Output(podmanLimit, "podman", "untag", id, name); code != 0 {
			s.say("podman: image %s keeps the name %s and stays; Podman: %s", id, name, podman.Reason(problem))
			return
		}
		s.say("podman: image %s: the name %s is gone (put it back: podman tag %s %s)", id, name, id, name)
	}
	if _, problem, code := s.Output(podmanLimit, "podman", "rmi", "--no-prune", id); code != 0 {
		s.say("podman: image %s stays; Podman: %s", id, podman.Reason(problem))
		return
	}
	s.say("podman: removed image %s, with the names %q", id, last)
}

func (s *runnerSweep) mayRemoveImage(rules podman.Rules, id string) (names []string, ok bool) {
	ok, keptBy, names := rules.MayRemoveImage(id, s.askPodman("image", "inspect", id))
	if keptBy != "" {
		s.say("podman: image %s stays (%s)", id, keptBy)
	}
	return names, ok
}

// podmanMayGoOn checks for a job, unless the settings say to go on under one.
func (s *runnerSweep) podmanMayGoOn() bool {
	return s.settings.PodmanIgnoresJobs() || s.mayGoOn("podman")
}

func (s *runnerSweep) podmanRemove(kind, id string, args ...string) {
	if s.settings.DryRun {
		s.say("DRY-RUN: podman: would remove %s %s", kind, id)
		return
	}
	if _, problem, code := s.Output(podmanLimit, "podman", args...); code != 0 {
		s.say("podman: %s %s stays; Podman: %s", kind, id, podman.Reason(problem))
		return
	}
	s.say("podman: removed %s %s", kind, id)
}

// podmanOfOwners runs the Podman stage once more as each user who has a runner:
// root does not see their containers and images.
func (s *runnerSweep) podmanOfOwners(installs []*folders.Tree) {
	var owners []int
	for _, install := range installs {
		owners = append(owners, install.Owner())
	}
	for _, owner := range runner.OtherOwners(s.user, owners) {
		if !s.inTime() {
			return
		}
		name, home, err := s.lookUp(owner)
		if err != nil {
			s.say("podman: the user %d is unknown: %v", owner, err)
			continue
		}
		s.say("podman: as %s, for the engine of that user", name)
		if code := s.Show(s.out, "runuser", runner.PodmanArgsFor(name, owner, home, s.self)...); code != 0 {
			s.say("podman: the sweep as %s failed with %d (non-fatal)", name, code)
		}
	}
}
