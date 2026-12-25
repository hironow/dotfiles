package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"time"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/plugins"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

// readers is how many settings are read at once. Each takes about a second.
const readers = 8

// claude keeps the shared plugins in every Claude home.
func (t *tool) claude(ctx context.Context, command plugins.Command) {
	run := reconcile.Run{Name: "claude-plugins", Recipe: "just claude-plugins-install", Check: command.Check}
	here, folders, err := t.claudeHomes()
	if err != nil {
		t.say(run.Line(report.Warn, err.Error()))
		return
	}
	declared, err := t.shared(ctx)
	if err != nil {
		t.say(run.Line(report.Warn, err.Error()))
		return
	}
	declared = declared.For(command)
	var servers plugins.Servers
	for _, folder := range folders {
		home := claudeHome{disk: t.disk, seat: here, declared: declared}
		home.seat.folder = filepath.Join(t.user, folder)
		home.seat.env = homes.ClaudeAt(t.env, home.seat.folder)
		t.say(run.Lines("~/"+folder, home.visit(ctx, command.Check))...)
		for _, manifest := range declared.Manifests(home.marketplaces) {
			text, _ := t.disk.ReadFile(manifest.Path) // no text is an unreadable manifest
			servers.Add(declared, manifest, text)
		}
	}
	t.say(run.Each(report.Warn, servers.Problems(t.started(ctx, servers.Commands())))...)
	t.say(run.Closing(t.said, len(folders),
		fmt.Sprintf("%d plugin(s) in %d Claude home(s)", len(declared.Plugins), len(folders)),
		"this machine has no Claude home")...)
}

// shared reads the declaration, with EGM at the release in force.
func (t *tool) shared(ctx context.Context) (plugins.Declared, error) {
	raw, err := t.disk.ReadFile(t.inRoot(plugins.Declaration))
	if err != nil {
		return plugins.Declared{}, err
	}
	declared, err := plugins.Parse(raw, t.root)
	if err != nil {
		return plugins.Declared{}, fmt.Errorf("cannot read %s: %w", plugins.Declaration, err)
	}
	release, err := t.release(ctx)
	return declared.Following(release), err
}

// release asks the Jev binary for the EGM release.
func (t *tool) release(ctx context.Context) (plugins.Release, error) {
	return plugins.ReadRelease(t.withJev().ask(ctx, callLimit, plugins.ReleaseQuery()))
}

// withJev is a seat that has the built Jev binary, and these programs.
func (t *tool) withJev(names ...string) seat {
	s := t.seat(append(names, t.jev())...)
	if path, found := s.programs[t.jev()]; found {
		s.programs["jev"] = path
	}
	return s
}

// started asks each language server for its version.
func (t *tool) started(ctx context.Context, servers []string) plugins.Answers {
	return t.seat(servers...).askAll(ctx, probeLimit, servers, plugins.VersionQuery)
}

// askAll asks one question about each name, several at once.
func (s seat) askAll(ctx context.Context, limit time.Duration, names []string, question func(string) []string) plugins.Answers {
	answers := plugins.Answers{}
	var guard sync.Mutex
	var group sync.WaitGroup
	free := make(chan struct{}, readers)
	for _, name := range names {
		group.Go(func() {
			free <- struct{}{}
			defer func() { <-free }()
			answer := s.ask(ctx, limit, question(name))
			guard.Lock()
			defer guard.Unlock()
			answers[name] = answer
		})
	}
	group.Wait()
	return answers
}

// claudeHome is one Claude home, and what it listed last.
type claudeHome struct {
	disk         port.Folders
	seat         seat
	declared     plugins.Declared
	marketplaces []plugins.ListedMarketplace
	installed    []plugins.Installed
}

// visit brings the home to the declaration, then looks at the settings of its
// plugins, and remembers what need not be done or read again. A check writes
// nothing.
func (h *claudeHome) visit(ctx context.Context, check bool) reconcile.Outcome {
	var outcome reconcile.Outcome
	text, err := h.disk.ReadFile(h.record())
	record := plugins.ParseRecord(text)
	if err != nil {
		record = plugins.Record{Broken: true}
	}
	outcome.Wrong(record.Problems()...)
	h.seat.settle(ctx, check, &outcome, func() ([]reconcile.Step, error) {
		var err error
		h.marketplaces, err = plugins.ReadMarketplaces(h.seat.ask(ctx, callLimit, plugins.MarketplaceList()))
		return h.declared.MarketplaceSteps(h.marketplaces), err
	})
	if outcome.Stopped() {
		return outcome // the plugins come from the marketplaces
	}
	h.seat.settle(ctx, check, &outcome, func() ([]reconcile.Step, error) {
		var err error
		h.installed, err = plugins.ReadPlugins(h.seat.ask(ctx, callLimit, plugins.PluginList()))
		return h.declared.PluginSteps(h.installed, record), err
	})
	if h.installed == nil {
		return outcome // the list could not be read, and that is said
	}
	answers := h.seat.askAll(ctx, callLimit, h.declared.ToAsk(h.installed, record), plugins.SettingsQuery)
	outcome.Wrong(h.declared.SettingsProblems(h.installed, record, answers)...)
	if check {
		return outcome
	}
	if err := h.remember(record, answers); err != nil {
		outcome.Wrong("cannot write " + plugins.RecordFile + ": " + err.Error())
	}
	return outcome
}

func (h *claudeHome) record() string { return filepath.Join(h.seat.folder, plugins.RecordFile) }

func (h *claudeHome) remember(record plugins.Record, answers plugins.Answers) error {
	text, err := record.After(h.declared, h.installed, answers)
	if err != nil || text == nil {
		return err
	}
	return h.disk.WriteFile(h.record(), text)
}
