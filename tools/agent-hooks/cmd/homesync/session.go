package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/goccy/go-json/jsontext"
	json "github.com/goccy/go-json/v2"

	"github.com/hironow/dotfiles/tools/agent-hooks/internal/homeplan"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/homeswitch"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/hookown"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/releasecleanup"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/releasestore"
	"github.com/hironow/dotfiles/tools/agent-hooks/internal/switchjournal"
)

// request is the first line: what the run is for.
type request struct {
	Operation string        `json:"operation"`
	Homes     []homeRequest `json:"homes"`
	// Registrations are every registration file that may name a release, and
	// Delete says to delete what none of them names. Both are for gc.
	Registrations []string `json:"registrations"`
	Delete        bool     `json:"delete"`
}

type homeRequest struct {
	Key       string          `json:"key"`
	Directory string          `json:"directory"`
	Harness   hookown.Harness `json:"harness"`
	// Scripts is the hooks value of the scripts' registration, and null when
	// there is no fragment of it.
	Scripts jsontext.Value `json:"scripts"`
	// ThirdParty are the file names of the hook scripts that are not ours.
	ThirdParty []string `json:"third_party"`
	// OlderGuards keeps Codex's guards of an earlier release beside this
	// one's, and Everything registers more than the guards. A caller that
	// names neither gets this release's guards alone.
	OlderGuards bool `json:"older_guards"`
	Everything  bool `json:"everything"`
}

// answer is the answer to the first line. When Stopped says why, the run is
// over.
type answer struct {
	Messages []string `json:"messages"`
	Stopped  string   `json:"stopped"`
	// Release says why there is no release, and is empty when there is one.
	Release string        `json:"release"`
	Changed bool          `json:"changed"`
	Homes   []homePlanned `json:"homes"`
}

type homePlanned struct {
	Key     string          `json:"key"`
	Action  homeplan.Action `json:"action"`
	Reason  string          `json:"reason"`
	Changed bool            `json:"changed"`
}

// applyRequest is every later line: the home to give its hooks now.
type applyRequest struct {
	Apply string `json:"apply"`
}

type applied struct {
	Key       string               `json:"key"`
	Action    homeplan.Action      `json:"action"`
	Status    switchjournal.Status `json:"status"`
	Reason    string               `json:"reason"`
	ReleaseID string               `json:"release_id"`
	Message   string               `json:"message"`
}

// Releases is this machine's releases, and the links that name them.
type Releases interface {
	homeswitch.Releases
	// Place is where the wiring of this machine's homes is.
	Place() switchjournal.Place
	// Lock keeps every other run from changing a home or a release.
	Lock() (release func(), err error)
	// Publish builds this checkout's release, unless it is there, and checks it.
	Publish() (switchjournal.Release, error)
	// Published is this checkout's release, when an earlier run published it.
	Published() (switchjournal.Release, error)
	// Hold keeps the releases as they are, and names what is there.
	Hold() (names []string, release func(), err error)
	// Delete deletes a release, for a caller that holds them.
	Delete(id string) error
	// Links are where the homes' links point.
	Links() ([]string, error)
}

// Shell is the shell that Codex runs a hook with.
type Shell interface {
	// Unready says why it cannot run agent-hook, or is "" when it can.
	Unready() string
}

// machine is everything outside this process that a session uses.
type machine struct {
	releases Releases
	disk     homeswitch.Disk
	shell    Shell
	// render is agent-hook render.
	render func(args []string, stdout, stderr io.Writer) int
}

// session is one run, from its first line to the end of its input.
type session struct {
	machine
	switcher homeswitch.Switcher
	orders   map[string]homeplan.Order
}

// serve answers the lines of one run. It holds the switch lock from the
// first answer to the end of the input, so that nobody changes a home
// between what this run says of it and what its caller does then.
func (m machine) serve(in io.Reader, out io.Writer) error {
	lines := jsontext.NewDecoder(in)
	var asked request
	if err := json.UnmarshalDecode(lines, &asked, json.RejectUnknownMembers(true)); err != nil {
		return fmt.Errorf("the first line: %w", err)
	}
	run, err := homeplan.RunOf(asked.Operation)
	if err != nil {
		return reply(out, answer{Stopped: err.Error()})
	}
	if run.Changes {
		unlock, err := m.releases.Lock()
		if err != nil {
			return reply(out, answer{Stopped: err.Error()})
		}
		defer unlock()
	}
	s := session{
		machine:  m,
		switcher: homeswitch.Switcher{Place: m.releases.Place(), Disk: m.disk, Releases: m.releases},
		orders:   map[string]homeplan.Order{},
	}
	told, err := s.begin(run, asked)
	if err != nil {
		told.Stopped = err.Error()
	}
	if err := reply(out, told); err != nil || told.Stopped != "" || !run.Applies() {
		return err
	}
	for {
		var next applyRequest
		err := json.UnmarshalDecode(lines, &next, json.RejectUnknownMembers(true))
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("a line: %w", err)
		}
		result := s.apply(next.Apply)
		if err := reply(out, applied{result.Key, result.Action, result.Status, result.Reason, result.ReleaseID, result.Message()}); err != nil {
			return err
		}
	}
}

func reply(out io.Writer, value any) error {
	line, err := json.Marshal(value)
	if err == nil {
		_, err = out.Write(append(line, '\n'))
	}
	return err
}

// begin does what comes before the homes, and plans each of them. An error
// ends the run, and what was told until then is still told.
func (s session) begin(run homeplan.Run, asked request) (answer, error) {
	var told answer
	if run.Changes {
		recovered, err := s.switcher.Recover()
		for _, r := range recovered {
			told.Changed = true
			told.Messages = append(told.Messages, homeplan.Recovered(r.Home, r.Result))
			told.Stopped = homeplan.RecoveryStop(r.Home, r.Result)
		}
		if err != nil || told.Stopped != "" {
			return told, err
		}
	}
	if run.Collects {
		lines, err := s.collect(asked.Registrations, asked.Delete)
		told.Messages = append(told.Messages, lines...)
		return told, err
	}
	release, err := s.release(run.Release)
	if err != nil {
		told.Release = err.Error()
	}
	if told.Stopped = run.Refusal(told.Release); told.Stopped != "" {
		return told, nil
	}
	for _, home := range asked.Homes {
		order, err := s.order(run, home, release, told.Release)
		if err != nil {
			return told, fmt.Errorf("%s: %w", home.Key, err)
		}
		s.orders[home.Key] = order
		decided := s.decide(order)
		told.Homes = append(told.Homes, homePlanned{home.Key, decided.Action, decided.Reason, decided.Changes})
		told.Changed = told.Changed || decided.Changes
	}
	return told, nil
}

// release is the release that the run gives, or nil.
func (s session) release(from homeplan.ReleaseSource) (*switchjournal.Release, error) {
	get := map[homeplan.ReleaseSource]func() (switchjournal.Release, error){
		homeplan.Publish: s.releases.Publish,
		homeplan.LookUp:  s.releases.Published,
	}[from]
	if get == nil {
		return nil, nil
	}
	release, err := get()
	if err != nil {
		return nil, err
	}
	return &release, nil
}

func (s session) order(run homeplan.Run, home homeRequest, release *switchjournal.Release, noRelease string) (homeplan.Order, error) {
	order := homeplan.Order{
		Operation: run.Plans,
		Key:       home.Key,
		Home:      hookown.Home{Harness: home.Harness, Directory: filepath.ToSlash(home.Directory), ThirdParty: home.ThirdParty},
		File:      s.switcher.Place.File(home.Directory, homeplan.FileName(home.Harness)),
		Reason:    noRelease,

		OlderGuards: home.OlderGuards,
		Everything:  home.Everything,
	}
	order, err := order.WithScripts(home.Scripts)
	if err != nil {
		return order, err
	}
	if order.AsksShell() {
		order.ShellReason = s.shell.Unready()
	}
	if release == nil {
		return order, nil
	}
	var text, problem bytes.Buffer
	exit := s.render(order.Render(s.switcher.Place), &text, &problem)
	return order.Offered(*release, homeplan.Rendered{Exit: exit, Text: text.Bytes(), Problem: problem.String()}), nil
}

// decide plans a home from what is in it now.
func (s session) decide(order homeplan.Order) homeplan.Decided {
	seen, err := s.switcher.Look(order.Key, order.File)
	if err != nil {
		return order.Unreadable(err.Error())
	}
	return order.Decide(seen, s.switcher.Place)
}

// apply gives a home its hooks. The plan is made again, because the caller
// may have asked a person since the first one.
func (s session) apply(key string) homeplan.Result {
	order, ok := s.orders[key]
	if !ok {
		return homeplan.NotAsked(key)
	}
	decided := s.decide(order)
	return decided.Result(s.switcher.Run(decided.Switch))
}

// collect tells which releases nothing names, and deletes them when it is to.
func (s session) collect(registrations []string, remove bool) ([]string, error) {
	lines := []string{releasecleanup.Advice}
	names, release, err := s.releases.Hold()
	if err != nil {
		return lines, err
	}
	defer release()
	mentions, err := s.mentions(registrations)
	if err != nil {
		return lines, err
	}
	for _, name := range releasecleanup.Unreferenced(names, mentions) {
		lines = append(lines, "agent-hook gc: unreferenced "+s.switcher.Place.Release(name))
		mentions, err := s.mentions(registrations)
		if err != nil {
			return lines, err
		}
		goes, line := releasecleanup.Goes(name, mentions, remove)
		if goes {
			err = s.releases.Delete(name)
		}
		switch {
		case errors.Is(err, releasestore.ErrRunning):
			line = "agent-hook gc: kept " + name + "; " + err.Error()
		case err != nil:
			return lines, err
		}
		if line != "" {
			lines = append(lines, line)
		}
	}
	return lines, nil
}

// mentions are the texts that a home may start a release from.
func (s session) mentions(registrations []string) ([]string, error) {
	texts, err := s.releases.Links()
	if err != nil {
		return nil, err
	}
	for _, path := range registrations {
		text, err := s.disk.Read(path)
		if err != nil {
			return nil, err
		}
		texts = append(texts, string(text))
	}
	return texts, nil
}
