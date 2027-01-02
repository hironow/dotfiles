// Package aitools judges whether the AI tooling of this machine is complete:
// rtk and headroom, their telemetry, and how the agents are wired to them.
//
// The upstream checks compare each contract dotfiles relies on with the
// installed tool, so an rtk or headroom upgrade that breaks one shows up
// here.
//
// The package is pure: values in, lines out.
package aitools

import (
	"slices"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

// Name is the name of the whole check.
const Name = "ai-tools"

// Text is a file as the shell read it. With neither a body nor a problem
// there is no such file.
type Text struct {
	Body    []byte
	Problem string
}

// Facts is what the shell read for these checks.
type Facts struct {
	Host machine.Host
	Home string
	// Env is the environment of this shell, and UserEnv what Windows keeps
	// for the User, both as NAME=value.
	Env, UserEnv      []string
	UnreadableUserEnv []string
	// Rtk and Headroom are the copies on PATH.
	Rtk, Headroom Copies
	// RtkHelp and the next three are what the tools say about themselves.
	RtkHelp           machine.Answer
	RtkTelemetry      machine.Answer
	HeadroomTelemetry machine.Answer
	HeadroomProxyHelp machine.Answer
	// RtkExtension is the vendored Pi extension of this checkout.
	RtkExtension Text
	// ClaudeHomes are the declared ones that exist. HomesProblem says why the
	// declaration could not be read.
	ClaudeHomes  []ClaudeHome
	HomesProblem string
	// PiExtensions are the names of PiExtensions that are placed.
	PiExtensions []string
	// CodexFiles are those of CodexFiles in Codex's home.
	CodexFiles []Text
	Mise       MiseConfig
	Skills     SkillsStore
	GitBash    GitBash
	// Jev is the answer of `jev facts --json`.
	Jev machine.Answer
}

// Report are the lines of these checks, in the order they are printed.
func Report(facts Facts) []machine.Finding {
	claude, unreadable := settingsOf(facts.ClaudeHomes)
	return slices.Concat(
		facts.Mise.findings(),
		facts.Rtk.findings(facts.Host, "rtk", "rtk"),
		facts.Headroom.findings(facts.Host, "headroom", "pypi:headroom-ai"),
		facts.rtkExtension(),
		facts.homes(),
		unreadable,
		facts.telemetry(claude),
		facts.rtkTelemetry(),
		facts.headroomTelemetry(),
		facts.rtkGuard(),
		rtkHook(claude),
		facts.piExtensions(),
		facts.Skills.findings(),
		facts.headroomRouting(claude),
		facts.claudeGitBash(),
		facts.jev(),
	)
}

// homes: without the declaration no home is checked, so that is said.
func (f Facts) homes() []machine.Finding {
	if f.HomesProblem == "" {
		return nil
	}
	return one(report.Warn, "claude-homes", "no Claude home was checked: "+f.HomesProblem)
}

func one(level report.Level, name, detail string) []machine.Finding {
	return []machine.Finding{{Line: report.Line{Level: level, Name: name, Detail: detail}}}
}
