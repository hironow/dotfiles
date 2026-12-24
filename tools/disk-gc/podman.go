package main

import (
	"errors"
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
	if !podman.NewEnough(s.askPodman("--version")) {
		s.say("podman: version 5 or newer is needed; everything stays")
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
	list, _, code := s.Output(podmanLimit, "podman", "images", "--quiet", "--no-trunc")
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

// askPodman returns what Podman printed, or nothing if it failed: what it printed
// before an error is no answer.
func (s *runnerSweep) askPodman(args ...string) string {
	out, _, code := s.Output(podmanLimit, "podman", args...)
	if code != 0 {
		return ""
	}
	return out
}

// containers reads every container. Without one of them nobody knows which
// images are in use.
func (s *runnerSweep) containers() (containers []podman.Container, err error) {
	list, _, code := s.Output(podmanLimit, "podman", "ps", "--all", "--quiet", "--no-trunc")
	if code != 0 {
		return nil, errors.New("cannot list the containers")
	}
	ids, err := podman.ContainerIDs(list)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		container, err := podman.ReadContainer(id, s.askPodman("container", "inspect", id))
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
		if s.podmanMayGoOn() {
			s.podmanRemove("container", id, "rm", id)
		}
	}
	return nil
}

// podmanImage looks at the image twice: a job may have pulled it again, or a
// person may have protected it, while the containers were read.
func (s *runnerSweep) podmanImage(rules podman.Rules, id string) error {
	if !s.mayRemoveImage(rules, id) {
		return nil
	}
	containers, err := s.containers()
	if err != nil {
		return err
	}
	if !podman.InUse(containers, id) && s.podmanMayGoOn() && s.mayRemoveImage(rules, id) {
		s.podmanRemove("image", id, "rmi", "--no-prune", id)
	}
	return nil
}

func (s *runnerSweep) mayRemoveImage(rules podman.Rules, id string) bool {
	ok, keptBy := rules.MayRemoveImage(id, s.askPodman("image", "inspect", id))
	if keptBy != "" {
		s.say("podman: image %s stays (%s)", id, keptBy)
	}
	return ok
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
	if _, _, code := s.Output(podmanLimit, "podman", args...); code != 0 {
		s.say("podman: %s %s stays; Podman refused", kind, id)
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
