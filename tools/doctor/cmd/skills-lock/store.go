package main

import (
	"context"
	"strings"
	"time"

	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
)

func (t *tool) check(declared []skills.Record) int {
	if taken := skills.Collisions(declared); len(taken) > 0 {
		t.warn("❌ the declaration lets a third-party skill shadow a %s name: %s", skills.SelfSource, strings.Join(taken, ", "))
		return 1
	}
	t.say("✅ no third-party skill collides with a %s name", skills.SelfSource)
	return 0
}

func (t *tool) dump(committed []skills.Record, allowSelfDrop bool) int {
	installed, err := t.installed()
	if err != nil || len(installed) == 0 {
		t.warn("❌ the lock of the skills CLI (~/%s) names no skill, so there is nothing to declare: %v", skills.MachineLock, err)
		return 1
	}
	folders, err := t.stored()
	if err != nil {
		t.warn("❌ cannot read the store (~/%s): %v", skills.Store, err)
		return 1
	}
	records, notes := skills.Normalize(installed, folders)
	for _, note := range notes {
		t.warn("%s", note)
	}
	if dropped := skills.DroppedSelf(committed, records); len(dropped) > 0 && !allowSelfDrop {
		t.warn("❌ %s records missing or re-sourced in the machine lock (refusing to commit the loss; --allow-self-drop overrides): %s",
			skills.SelfSource, strings.Join(dropped, ", "))
		return 1
	}
	records, private, unconfirmed := skills.Withhold(records, t.visibility(skills.Sources(records)))
	if len(unconfirmed) > 0 {
		t.warn("❌ could not confirm that these sources are public (gh missing, not logged in, or offline); the declaration is left as it was: %s",
			strings.Join(unconfirmed, ", "))
		return 1
	}
	if len(private) > 0 {
		t.warn("⚠️  withheld from the public declaration (private source): %s", strings.Join(private, ", "))
	}
	if err := t.declare(records); err != nil {
		t.warn("❌ cannot write %s: %v", skills.Declaration, err)
		return 1
	}
	t.say("✅ dumped %d skills (%d from %s) -> %s", len(records), skills.CountOurs(records), skills.SelfSource, skills.Declaration)
	if taken := skills.Collisions(records); len(taken) > 0 {
		t.warn("❌ name collisions: %s", strings.Join(taken, ", "))
		return 1
	}
	return 0
}

func (t *tool) declare(records []skills.Record) error {
	text, err := skills.RenderDeclaration(records)
	if err != nil {
		return err
	}
	return t.disk.WriteFile(t.inRoot(skills.Declaration), text)
}

// visibility asks GitHub about each source. The host is pinned: every source
// is a github.com repository, and GH_HOST may name another one.
func (t *tool) visibility(sources []string) map[string]skills.Visibility {
	visibility := map[string]skills.Visibility{}
	for _, source := range sources {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		answer, err := t.commands.Run(ctx, "gh", "api", "--hostname", "github.com", "repos/"+source, "--jq", ".private")
		cancel()
		if err == nil && answer.ExitCode == 0 {
			visibility[source] = skills.VisibilityOf(answer.Stdout)
		}
	}
	return visibility
}

func (t *tool) restore(declared []skills.Record, rules skills.Rules) int {
	failed := t.install(declared)
	placed := t.place(skills.RestoreOrder(declared), rules)
	if failed || placed != 0 {
		return 1
	}
	return t.rex([]string{"skill", "setup"}, true)
}

// install puts what the store lacks into it. A lock that cannot be read
// stops only this part: what the store holds is still placed.
func (t *tool) install(declared []skills.Record) (failed bool) {
	installed, errLock := t.installed()
	folders, errStore := t.stored()
	cli, errVersion := t.cli()
	for _, err := range []error{errLock, errStore, errVersion} {
		if err != nil {
			t.warn("❌ nothing was installed into the store: %v", err)
			return true
		}
	}
	failures := 0
	for _, record := range skills.ToInstall(declared, installed, folders) {
		t.say("⬇️  %s <- %s", record.InstalledDir, record.Source)
		done := t.attach(cli.Add(record))
		if again, source := cli.AddFromFolder(record); !done && again != nil {
			t.say("↪️  %s: retrying from %s", record.InstalledDir, source)
			done = t.attach(again)
		}
		if !done {
			failures++
			t.warn("❌ restore failed: %s", record.InstalledDir)
		}
	}
	mark := "✅"
	if failures > 0 {
		mark = "⚠️"
	}
	t.say("%s store restore done (%d failures)", mark, failures)
	return failures > 0
}

func (t *tool) updateAll(declared []skills.Record, rules skills.Rules) int {
	cli, err := t.cli()
	if err != nil {
		t.warn("❌ %v", err)
		return 1
	}
	t.say("🔄 refreshing the store with the pinned skills CLI")
	done := t.attach(cli.UpdateAll())
	if !done {
		// One upstream that fails must not leave the homes without every
		// other skill that did move.
		t.warn("⚠️  skills update reported failures; placing what the store holds")
	}
	placed := t.place(declared, rules)
	if !done {
		return 1
	}
	return placed
}

// updateOne moves one declared skill to its upstream HEAD, records its new
// hash, and places only it. The CLI cannot move a skill back, so a placement
// that fails keeps the new hash (ADR-0074).
func (t *tool) updateOne(declared []skills.Record, name string, rules skills.Rules) int {
	record, found := skills.Find(declared, name)
	if !found {
		t.warn("❌ %s is not a declared skill", name)
		return 1
	}
	cli, err := t.cli()
	if err != nil {
		t.warn("❌ %v", err)
		return 1
	}
	if folders, err := t.stored(); err != nil || !folders[name] {
		t.warn("❌ %s is not in this store; run `just restore-skills-lock` first", name)
		return 1
	}
	command := cli.UpdateOne(record)
	installed, err := t.installed()
	if err != nil {
		t.warn("❌ cannot read the lock of the skills CLI (~/%s): %v", skills.MachineLock, err)
		return 1
	}
	if skills.FromElsewhere(installed, record) {
		t.warn("❌ this machine has %s from another source than the declared %s, so nothing was updated or declared. To move only the store: %s",
			name, record.Source, strings.Join(command, " "))
		return 1
	}
	t.say("🔄 updating %s from %s with the pinned skills CLI", name, record.Source)
	hash := ""
	if t.attach(command) {
		if installed, err = t.installed(); err != nil {
			t.warn("❌ cannot read the lock of the skills CLI (~/%s): %v", skills.MachineLock, err)
		} else {
			hash = skills.InstalledHash(installed, record)
		}
	}
	switch record.MovementTo(hash) {
	case skills.NotUpdated:
		t.warn("❌ skills update failed for %s", name)
		return 1
	case skills.AlreadyNewest:
		t.say("✅ %s is already at its upstream HEAD (%.12s)", name, hash)
	case skills.Moved:
		if err := t.declare(skills.WithHash(declared, record, hash)); err != nil {
			t.warn("❌ cannot write %s: %v", skills.Declaration, err)
			return 1
		}
		t.say("✅ %s: %.12s -> %.12s", name, record.SkillFolderHash, hash)
	}
	return t.place([]skills.Record{record}, rules)
}

// rex hands over to Rex's own CLI, when this machine has it. A restore may
// run before the first login puts Rex on PATH.
func (t *tool) rex(arguments []string, optional bool) int {
	for _, name := range skills.RexCommands(t.os) {
		cli, err := t.commands.Look(name)
		if err != nil {
			continue
		}
		code, err := t.terminal.Attach(context.Background(), t.env, append([]string{cli}, arguments...)...)
		if err != nil {
			t.warn("❌ rex did not start: %v", err)
			return 1
		}
		return code
	}
	t.warn("Rex CLI not installed")
	if optional {
		return 0
	}
	return 1
}
