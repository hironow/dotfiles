// Command skills-lock keeps the declared skills: what the skills CLI holds in
// its store on this machine, the committed declaration, and the agent homes
// that show the store.
//
// The skills CLI owns the store (~/.agents/skills) and its own lock. This
// tool only asks it to write the store. It fills every agent home itself,
// because the CLI would delete a same-named folder there without comparing.
package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/hironow/dotfiles/tools/doctor/internal/homes"
	"github.com/hironow/dotfiles/tools/doctor/internal/skills"
	"github.com/hironow/dotfiles/tools/doctor/internal/system"
	"github.com/hironow/dotfiles/tools/doctor/port"
)

const usage = `skills-lock -- keep the declared skills in the store and in every agent home

  dump      write the skills CLI's lock into the committed declaration. It
            fails when one of ours vanished or came from another source. A
            skill from a private repository is left out and named; a source
            whose visibility cannot be told stops the dump before it writes
  restore   install every declared skill the store lacks, ours last, then place
  update    refresh the store with the pinned skills CLI, then place
  place     show every declared skill in every agent home: a link to the
            store, or a tracked copy where links cannot be made
  check     fail when another source takes the name of one of ours
  rex-setup, rex-status, rex-remove   manage the Rex skill and hooks

  --force             place: also replace what differs from the store
  --copy              place: copy instead of linking
  --only <name>       update: move one declared skill and record its new hash
  --allow-self-drop   dump: accept that one of ours disappeared
  --dry-run           rex-setup, rex-remove: show what would change
  --root <dir>        the checkout with the declaration (default: here)

SKILLS_LOCK_HOME points a run at another user's home, for a rehearsal.`

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	command, err := skills.ParseArguments(args)
	if err != nil {
		fmt.Fprintf(os.Stderr, "skills-lock: %v (see --help)\n", err)
		return 2
	}
	if command.Help {
		fmt.Println(usage)
		return 0
	}
	t, err := thisMachine(command.Root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "❌ %v\n", err)
		return 1
	}
	return t.do(command)
}

// tool is the shell around the core: this machine through the ports.
type tool struct {
	disk     port.Folders
	commands port.Commands
	terminal port.Terminal
	out, err io.Writer
	// root is the checkout, user the home whose skills are kept.
	root, user string
	// env is what a child gets.
	env   []string
	os    string
	token func() string
}

func thisMachine(root string) (*tool, error) {
	rehearsal := os.Getenv("SKILLS_LOCK_HOME")
	user := rehearsal
	if user == "" {
		var err error
		if user, err = os.UserHomeDir(); err != nil {
			return nil, err
		}
	}
	return &tool{
		disk: system.Folders{}, commands: system.Commands{}, terminal: system.Terminal{},
		out: os.Stdout, err: os.Stderr, root: root, user: user,
		env: skills.Rehearsal(os.Environ(), rehearsal), os: runtime.GOOS,
		token: func() string {
			var random [8]byte
			_, _ = rand.Read(random[:]) // it never fails (crypto/rand)
			return hex.EncodeToString(random[:])
		},
	}, nil
}

func (t *tool) say(format string, args ...any)  { fmt.Fprintf(t.out, format+"\n", args...) }
func (t *tool) warn(format string, args ...any) { fmt.Fprintf(t.err, format+"\n", args...) }

func (t *tool) do(command skills.Command) int {
	if command.Rex() {
		return t.rex(command.RexArguments(), false)
	}
	declared, err := t.declared()
	if err != nil {
		t.warn("❌ cannot read %s: %v", skills.Declaration, err)
		return 1
	}
	rules := skills.Rules{Links: !command.Copy, Force: command.Force}
	switch command.Name {
	case skills.Dump:
		return t.dump(declared, command.AllowSelfDrop)
	case skills.Restore:
		return t.restore(declared, rules)
	case skills.Update:
		if command.One() {
			return t.updateOne(declared, command.Only, rules)
		}
		return t.updateAll(declared, rules)
	case skills.Place:
		return t.place(declared, rules)
	}
	return t.check(declared)
}

// inRoot is a path below the checkout, given as a slash path.
func (t *tool) inRoot(name string) string { return filepath.Join(t.root, filepath.FromSlash(name)) }

func (t *tool) inHome(name string) string { return filepath.Join(t.user, filepath.FromSlash(name)) }

func (t *tool) declared() ([]skills.Record, error) {
	raw, err := t.disk.ReadFile(t.inRoot(skills.Declaration))
	if err != nil {
		return nil, err
	}
	return skills.ParseDeclaration(raw)
}

// installed reads the skills CLI's lock.
func (t *tool) installed() ([]skills.Installed, error) {
	raw, err := t.disk.ReadFile(t.inHome(skills.MachineLock))
	if err != nil {
		return nil, err
	}
	return skills.ParseMachineLock(raw)
}

// stored lists the skill folders in the store.
func (t *tool) stored() (map[string]bool, error) {
	folders := map[string]bool{}
	names, err := t.disk.List(t.inHome(skills.Store))
	for _, name := range names {
		kind, errKind := t.disk.KindOf(filepath.Join(t.inHome(skills.Store), name))
		if errKind == nil && kind.HoldsSkill(name) {
			folders[name] = true
		}
	}
	return folders, err
}

// cli is the skills CLI at the version the checkout pins.
func (t *tool) cli() (skills.Cli, error) {
	raw, err := t.disk.ReadFile(t.inRoot(skills.CliVersionFile))
	if err != nil {
		return skills.Cli{}, err
	}
	return skills.ParseCliVersion(string(raw))
}

// attach runs a child on the person's terminal and says whether it worked.
func (t *tool) attach(command []string) bool {
	code, err := t.terminal.Attach(context.Background(), t.env, command...)
	if err != nil {
		t.warn("❌ %s did not start: %v", command[0], err)
	}
	return err == nil && code == 0
}

func (t *tool) place(records []skills.Record, rules skills.Rules) int {
	raw, err := t.disk.ReadFile(t.inRoot(homes.Declaration))
	if err != nil {
		t.warn("❌ cannot read %s: %v", homes.Declaration, err)
		return 1
	}
	declared, err := homes.Parse(raw)
	if err != nil {
		t.warn("❌ cannot read %s: %v", homes.Declaration, err)
		return 1
	}
	p := placer{disk: t.disk, user: t.user, homes: homes.WithSkills(declared), token: t.token}
	report := p.place(records, rules)
	for _, message := range report.Messages() {
		if message.Problem {
			t.warn("%s", message.Text)
		} else {
			t.say("%s", message.Text)
		}
	}
	return report.ExitCode()
}
