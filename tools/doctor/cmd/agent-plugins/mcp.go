package main

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/mcp"
	"github.com/hironow/dotfiles/tools/doctor/internal/reconcile"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// headroom registers headroom's MCP server in every Claude home.
func (t *tool) headroom(ctx context.Context, check bool) {
	run := reconcile.Run{Name: "headroom-mcp", Recipe: "just headroom-mcp-register", Check: check}
	here, folders, err := t.claudeHomes()
	if err != nil {
		t.say(run.Line(report.Warn, err.Error()))
		return
	}
	for _, place := range mcp.ClaudeHomes(filepath.ToSlash(t.user), folders) {
		var outcome reconcile.Outcome
		here.in(place).settle(ctx, check, &outcome, func() ([]reconcile.Step, error) {
			text, err := t.disk.ReadFile(place.File)
			if err != nil {
				return nil, err
			}
			return mcp.HeadroomSteps(text)
		})
		t.say(run.Lines("~/"+filepath.Base(place.Home), outcome)...)
	}
	t.say(run.Closing(t.said, len(folders),
		fmt.Sprintf("headroom registered, egress off, in %d Claude home(s)", len(folders)),
		"this machine has no Claude home")...)
}

// declaredMcp registers the declared MCP servers with every agent.
func (t *tool) declaredMcp(ctx context.Context, check bool) {
	run := reconcile.Run{Name: "agent-mcp", Recipe: "just agent-mcp-install", Check: check}
	servers, places, err := t.registries()
	if err != nil {
		t.say(run.Line(report.Warn, err.Error()))
		return
	}
	seats := map[string]seat{}
	for _, kind := range mcp.Kinds() {
		names := mcp.Executables(kind)
		s := t.seat(names...)
		name := s.first(names)
		if name == "" {
			t.say(run.Line(report.Info, strings.Join(names, " / ")+" not on PATH; skipped"))
			continue
		}
		s.programs[kind] = s.programs[name]
		seats[kind] = s
	}
	var held []mcp.Held
	for _, place := range places {
		s, here := seats[place.Kind]
		if !here || t.unused(place) {
			continue
		}
		outcome, registry := t.register(ctx, s.in(place), check, place, servers)
		t.say(run.Lines(place.Label, outcome)...)
		t.say(run.Each(report.Info, servers.SignIns(place.Kind, outcome.Fixed))...)
		held = append(held, mcp.Held{Place: place, Registry: registry})
	}
	t.say(run.Each(report.Info, servers.Guidance(held))...)
	t.say(run.Closing(t.said, len(seats), fmt.Sprintf("declared MCP servers registered in %d place(s)", len(held)),
		"this machine has no agent")...)
}

func (t *tool) registries() (mcp.Declared, []mcp.Place, error) {
	folders, err := t.claudeFolders()
	if err != nil {
		return mcp.Declared{}, nil, err
	}
	raw, err := t.disk.ReadFile(t.inRoot(mcp.Declaration))
	if err != nil {
		return mcp.Declared{}, nil, err
	}
	servers, err := mcp.Parse(raw)
	if err != nil {
		return mcp.Declared{}, nil, fmt.Errorf("cannot read %s: %w", mcp.Declaration, err)
	}
	return servers, mcp.Places(filepath.ToSlash(t.user), folders, t.variables()), nil
}

// unused says that nobody keeps a registry at a place that need not be there.
func (t *tool) unused(place mcp.Place) bool {
	if !place.Optional {
		return false
	}
	info, err := t.files.Stat(place.File)
	return err == nil && !info.Exists
}

// in is the seat of the agent whose registry this is.
func (s seat) in(place mcp.Place) seat {
	place.Home = filepath.FromSlash(place.Home)
	s.folder, s.env = place.Folder(s.folder), place.Environment(s.env)
	return s
}

// register brings one registry to the declaration, and returns it as it was
// read last.
func (t *tool) register(ctx context.Context, s seat, check bool, place mcp.Place, servers mcp.Declared) (outcome reconcile.Outcome, registry mcp.Registry) {
	s.settle(ctx, check, &outcome, func() ([]reconcile.Step, error) {
		registry = nil
		text, err := t.disk.ReadFile(place.File)
		if err != nil {
			return nil, err
		}
		if registry, err = mcp.ReadRegistry(place.Kind, text); err != nil {
			return nil, err
		}
		return servers.Steps(place.Kind, registry), nil
	})
	return outcome, registry
}
