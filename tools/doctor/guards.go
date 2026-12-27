package main

import (
	"cmp"
	"context"
	"path/filepath"

	"github.com/hironow/dotfiles/tools/doctor/internal/guards"
	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
)

// guards starts the guards that the agent homes register, in a folder that
// goes away again.
func (d *doctor) guards() guards.Facts {
	shell := guards.CodexShell(d.host, d.env("SHELL"), d.where("sh"), cmp.Or(d.where("pwsh"), d.where("powershell")))
	facts := guards.Facts{Plan: guards.Read(d.guardedHomes(), shell)}
	folder, remove, err := d.hooks.Scratch()
	if err != nil {
		facts.Problem = err.Error()
		return facts
	}
	defer remove()
	for _, question := range facts.Plan.Questions(folder) {
		facts.Answers = append(facts.Answers, d.put(question, folder))
	}
	return facts
}

// put starts a guard with one question.
func (d *doctor) put(question guards.Question, folder string) guards.Answer {
	ctx, cancel := context.WithTimeout(context.Background(), guards.Limit)
	defer cancel()
	out, err := d.hooks.Ask(ctx, folder, question.Input, question.Guard.Program, question.Guard.Args...)
	if err != nil {
		return guards.Answer{Question: question, Problem: err.Error()}
	}
	return guards.Answer{Question: question, ExitCode: out.ExitCode, Stdout: out.Stdout, Stderr: out.Stderr}
}

// guardedHomes are the homes whose agents run guards, with their hooks.
func (d *doctor) guardedHomes() []guards.Home {
	var found []guards.Home
	claude, problem := d.claudeHomes()
	if problem != "" {
		found = append(found, guards.Home{Name: homes.Declaration, Kind: homes.Claude, Problem: problem})
	}
	for _, home := range claude {
		found = append(found, guards.Home{
			Name: "~/" + home.Folder, Kind: homes.Claude,
			Registration: home.Settings.Body, Problem: home.Settings.Problem,
		})
	}
	codex := d.text(filepath.Join(homes.CodexHome(d.environ, d.home), "hooks.json"))
	return append(found, guards.Home{Name: "Codex", Kind: homes.Codex, Registration: codex.Body, Problem: codex.Problem})
}
