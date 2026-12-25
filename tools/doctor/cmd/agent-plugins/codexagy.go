package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/plugins"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// codexAgy gives Codex and Antigravity EGM at the release Pi has. Codex and
// Antigravity have no declaration of their own to follow.
func (t *tool) codexAgy(ctx context.Context, check bool) {
	run := reconcile.Run{Name: "codex-agy-plugins", Recipe: "just codex-agy-plugins-install", Check: check}
	release, err := t.release(ctx)
	if err != nil {
		t.say(run.Line(report.Warn, err.Error()))
		return
	}
	visited := 0
	visit := func(s seat, steps func() ([]reconcile.Step, error)) {
		visited++
		var outcome reconcile.Outcome
		s.settle(ctx, check, &outcome, steps)
		t.say(run.Lines("", outcome)...)
	}
	names := plugins.AntigravityNames()
	s := t.withJev(append(names, "codex", "git")...)
	if s.programs["codex"] == "" {
		t.say(run.Line(report.Info, "codex not on PATH; skipped"))
	} else {
		visit(s, func() ([]reconcile.Step, error) { return s.codexSteps(ctx, release) })
	}
	if name := s.first(names); name == "" {
		t.say(run.Line(report.Info, strings.Join(names, " / ")+" not on PATH; skipped"))
	} else {
		bundle := filepath.Join(homes.PiAgent(t.variables(), t.user), filepath.FromSlash(release.Relative))
		visit(s, func() ([]reconcile.Step, error) {
			return release.AntigravitySteps(name, bundle, s.ask(ctx, callLimit, plugins.AntigravityListing(name))), nil
		})
	}
	t.say(run.Closing(t.said, visited, fmt.Sprintf("EGM %s in %d agent(s)", release.Tag, visited),
		"neither Codex nor Antigravity is here")...)
}

// first is the first of these names that is on this machine.
func (s seat) first(names []string) string {
	for _, name := range names {
		if s.programs[name] != "" {
			return name
		}
	}
	return ""
}

func (s seat) codexSteps(ctx context.Context, release plugins.Release) ([]reconcile.Step, error) {
	checkout, err := plugins.CodexEgmCheckout(s.ask(ctx, callLimit, plugins.CodexMarketplaces()))
	if err != nil {
		return nil, err
	}
	head := ""
	if checkout != "" {
		if head, err = plugins.ReadHead(checkout, s.ask(ctx, callLimit, plugins.HeadQuery(checkout))); err != nil {
			return nil, err
		}
	}
	var installed []plugins.CodexPlugin
	for _, listing := range plugins.CodexListings() {
		listed, err := plugins.ReadCodexPlugins(listing, s.ask(ctx, callLimit, listing))
		if err != nil {
			return nil, err
		}
		installed = append(installed, listed...)
	}
	return release.CodexSteps(head, installed), nil
}
