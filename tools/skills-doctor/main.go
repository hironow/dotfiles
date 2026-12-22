// skills-doctor checks the agent skills installed on this machine against
// reviewed records of attacks on published skills. It reads and never writes,
// and it never runs what it reads.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/hironow/dotfiles/tools/skills-doctor/internal/host"
	"github.com/hironow/dotfiles/tools/skills-doctor/internal/skills"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	code := run(ctx, os.Args[1:], os.Stdout, ports{published: host.Git{Base: host.GitHub}, machines: host.Podman{}, now: time.Now()})
	stop()
	os.Exit(code)
}

// ports is everything outside the disk that a run can reach.
type ports struct {
	published host.Published
	machines  host.Machines
	now       time.Time
}

const usage = "usage: skills-doctor [--upstream] [--podman] [--root <dir>]... [--home <dir>] [--source <tools/skills-doctor>]"

type options struct {
	home, source     string
	state            string // the current user's XDG_STATE_HOME, "" for another home
	roots            []string
	upstream, podman bool
	help             bool
}

func parse(args []string) (options, error) {
	var o options
	flags := flag.NewFlagSet("skills-doctor", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&o.home, "home", "", "")
	flags.StringVar(&o.source, "source", "", "")
	flags.BoolVar(&o.upstream, "upstream", false, "")
	flags.BoolVar(&o.podman, "podman", false, "")
	flags.BoolVar(&o.help, "help", false, "")
	flags.BoolVar(&o.help, "h", false, "")
	flags.Func("root", "", func(dir string) error {
		o.roots = append(o.roots, dir)
		return nil
	})
	if err := flags.Parse(args); err != nil {
		return o, fmt.Errorf("%w; %s", err, usage)
	}
	if flags.NArg() != 0 {
		return o, errors.New(usage)
	}
	if o.home == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return o, errors.New("cannot find the home folder; pass --home")
		}
		o.home, o.state = home, os.Getenv("XDG_STATE_HOME")
	}
	home, err := realFolder(o.home)
	if err != nil {
		return o, fmt.Errorf("--home %s: %w", o.home, err)
	}
	o.home = home
	for n, dir := range o.roots {
		tooWide := fmt.Errorf("--root %s: name a folder below the home folder or the filesystem root, not one of these or a network share", dir)
		full, err := filepath.Abs(dir)
		if err != nil {
			return o, fmt.Errorf("--root %s: %w", dir, err)
		}
		if skills.TooWide(full, o.home) {
			return o, tooWide
		}
		real, err := realFolder(full)
		if err != nil {
			return o, fmt.Errorf("--root %s: %w", dir, err)
		}
		if skills.TooWide(real, o.home) {
			return o, tooWide
		}
		o.roots[n] = real
	}
	return o, nil
}

// realFolder returns the absolute path of dir with every link resolved.
func realFolder(dir string) (string, error) {
	real, err := host.Real(dir)
	if err != nil {
		return "", fmt.Errorf("cannot be read: %w", err)
	}
	if info, err := os.Stat(real); err != nil || !info.IsDir() {
		return "", errors.New("not a folder")
	}
	return real, nil
}

func run(ctx context.Context, args []string, out io.Writer, p ports) int {
	o, err := parse(args)
	if err != nil {
		return skills.Report(out, []skills.Finding{{Level: "ERR", Name: "skills-arguments", Detail: err.Error()}})
	}
	if o.help {
		fmt.Fprint(out, helpText)
		return 0
	}
	if o.source != "" && !SourceMatches(o.source) {
		return skills.Report(out, []skills.Finding{{Level: "WARN", Name: "skills-build", Detail: "missing or changed source, or a stale binary: run just skills-doctor-build; nothing was checked"}})
	}
	incidents, err := skills.Embedded()
	if err != nil {
		return skills.Report(out, []skills.Finding{{Level: "ERR", Name: "skills-incident", Detail: err.Error() + "; nothing was checked"}})
	}
	findings, err := check(ctx, o, p, incidents)
	if err != nil {
		findings = append(findings, skills.Finding{Level: "ERR", Name: "skills-scan", Detail: "stopped before the end, so this is no result: " + err.Error()})
	}
	return skills.Report(out, findings)
}

func check(ctx context.Context, o options, p ports, incidents []skills.Incident) ([]skills.Finding, error) {
	const here = "this machine"
	x := skills.NewIndicators(incidents)
	out := skills.RecordFindings(incidents, p.now)

	roots, skipped, unknown := findRoots(o)
	scan, entries, err := read(ctx, host.Disk{Roots: roots, Home: o.home}, x, o.upstream)
	if err != nil {
		return out, err
	}
	addUnread(&scan, unknown)
	out = append(out, skills.ScanFindings(here, scan, incidents)...)
	out = append(out, skills.SourceFindings(here, entries, x)...)
	if o.upstream {
		home := filepath.ToSlash(o.home)
		links := linkedPlaces(entries, home)
		published, failed := fetch(ctx, p.published, installedFrom(entries, home, scan, links))
		out = append(out, skills.UpstreamFindings(home, entries, scan, links, published, failed)...)
	}
	if o.podman {
		out = append(out, checkMachines(ctx, p.machines, x, incidents)...)
	}
	if len(skipped) > 0 {
		out = append(out, skills.Finding{Level: "INFO", Name: "skills-skipped", Detail: "recorded as projects but too wide to walk, or on a network share: " + strings.Join(skipped, ", ")})
	}
	return append(out, skills.Finding{Level: "INFO", Name: "skills-coverage", Detail: coverage(o)}), ctx.Err()
}

// findRoots returns what to walk: the agents' folders, the projects Claude
// Code recorded and the operator's --root folders. The home folder itself is
// not walked; the lock files the skills CLI may keep there are named. unread is
// what would have named more.
func findRoots(o options) (roots, skipped []string, unread []host.Unread) {
	dirs, unread := host.AgentHomes(o.home)
	projects, broken := recordedProjects(o.home)
	unread = append(unread, broken...)
	for _, project := range projects {
		if skills.TooWide(project, o.home) {
			skipped = append(skipped, project)
			continue
		}
		real, err := host.Real(filepath.FromSlash(project))
		if errors.Is(err, fs.ErrNotExist) {
			continue // a project that is gone holds nothing
		}
		if err != nil {
			unread = append(unread, host.Unread{Path: project, Reason: err.Error()})
			continue
		}
		if skills.TooWide(real, o.home) {
			skipped = append(skipped, project)
			continue
		}
		dirs = append(dirs, real)
	}
	dirs = append(dirs, o.roots...)
	for n, dir := range dirs {
		dirs[n] = filepath.ToSlash(dir)
	}
	for _, dir := range skills.Outermost(dirs) {
		roots = append(roots, filepath.FromSlash(dir))
	}
	roots = append(roots, filepath.Join(o.home, skills.ProjectLock))
	if o.state != "" {
		roots = append(roots, filepath.Join(o.state, "skills", skills.GlobalLock))
	}
	return roots, skipped, unread
}

// recordedProjects returns the projects in ~/.claude.json and ~/.claude*/.claude.json.
func recordedProjects(home string) (projects []string, unread []host.Unread) {
	const record = ".claude.json"
	names := []string{filepath.Join(home, record)}
	entries, _ := os.ReadDir(home) // host.AgentHomes names a home that cannot be read
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".claude") && !strings.HasPrefix(e.Name(), record) {
			names = append(names, filepath.Join(home, e.Name(), record))
		}
	}
	for _, name := range names {
		var data []byte
		real, err := host.Real(name)
		if err == nil {
			data, err = os.ReadFile(real) //nolint:gosec // G304: Claude Code's own record under the home folder.
		}
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, syscall.ENOTDIR) {
			continue
		}
		var found []string
		if err == nil {
			found, err = skills.Projects(data)
		}
		if err != nil {
			unread = append(unread, host.Unread{Path: filepath.ToSlash(name), Reason: "so the projects it records are unknown: " + err.Error(), InSkill: true})
		}
		projects = append(projects, found...)
	}
	slices.Sort(projects)
	return slices.Compact(projects), unread
}

// read matches every file as it comes and keeps only what the findings need.
func read(ctx context.Context, files host.SkillFiles, x skills.Indicators, withBlobs bool) (skills.Scan, []skills.LockEntry, error) {
	var mu sync.Mutex
	var scan skills.Scan
	var locks []host.File
	if withBlobs {
		scan.Blobs = map[string][]string{}
	}
	addContent := func(f host.File) {
		matches := x.MatchFile(f.Path, f.Data)
		var ids []string
		if withBlobs {
			ids = skills.BlobIDs(f.Data)
		}
		mu.Lock()
		defer mu.Unlock()
		scan.Files = append(scan.Files, f.Path)
		for _, m := range matches {
			scan.Hits = append(scan.Hits, skills.Hit{Path: f.Path, Match: m})
		}
		if withBlobs {
			scan.Blobs[f.Path] = ids
		}
	}
	unread, err := files.Each(ctx, func(f host.File) {
		if !skills.IsLock(f.Path) {
			addContent(f)
			return
		}
		mu.Lock()
		defer mu.Unlock()
		locks = append(locks, f)
	})
	addUnread(&scan, unread)

	slices.SortFunc(locks, func(a, b host.File) int { return strings.Compare(a.Path, b.Path) })
	dirs := scan.SkillDirs()
	var entries []skills.LockEntry
	for _, f := range locks {
		if skills.Inside(f.Path, dirs) {
			addContent(f)
		}
		recorded, err := skills.ParseLock(f.Path, f.Data)
		if err != nil {
			scan.Unread = append(scan.Unread, skills.Unread{Path: f.Path, Reason: err.Error()})
		}
		entries = append(entries, recorded...)
	}
	return scan, entries, err
}

func addUnread(scan *skills.Scan, unread []host.Unread) {
	for _, u := range unread {
		if u.InSkill {
			scan.Unread = append(scan.Unread, skills.Unread{Path: u.Path, Reason: u.Reason})
		} else {
			scan.Unsearched = append(scan.Unsearched, skills.Unread{Path: u.Path, Reason: u.Reason})
		}
	}
}

// linkedPlaces returns the real path of every place of a recorded skill that is
// a link: the scan knows a folder by its real path only.
func linkedPlaces(entries []skills.LockEntry, home string) map[string]string {
	links := map[string]string{}
	for _, e := range entries {
		for _, place := range e.Places(home) {
			if real, err := host.Real(filepath.FromSlash(place)); err == nil && filepath.ToSlash(real) != place {
				links[place] = filepath.ToSlash(real)
			}
		}
	}
	return links
}

// installedFrom returns the repositories of the recorded skills that are
// installed, each once.
func installedFrom(entries []skills.LockEntry, home string, scan skills.Scan, links map[string]string) []string {
	dirs := scan.SkillDirs()
	var repos []string
	for _, e := range entries {
		if repo := e.Repository(); repo != "" && !slices.Contains(repos, repo) && skills.InstalledDir(e, home, dirs, links) != "" {
			repos = append(repos, repo)
		}
	}
	return repos
}

const (
	fetchesAtOnce = 8
	fetchTimeout  = 5 * time.Minute
)

func fetch(ctx context.Context, p host.Published, repos []string) (published map[string]map[string]bool, failed map[string]string) {
	published, failed = map[string]map[string]bool{}, map[string]string{}
	var mu sync.Mutex
	var wait sync.WaitGroup
	free := make(chan struct{}, fetchesAtOnce)
	for _, repo := range repos {
		wait.Go(func() {
			free <- struct{}{}
			defer func() { <-free }()
			ctx, cancel := context.WithTimeout(ctx, fetchTimeout)
			defer cancel()
			ids, err := p.Objects(ctx, repo)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failed[repo] = err.Error()
				return
			}
			published[repo] = ids
		})
	}
	wait.Wait()
	return published, failed
}

func checkMachines(ctx context.Context, m host.Machines, x skills.Indicators, incidents []skills.Incident) []skills.Finding {
	const name = "skills-podman"
	all, err := m.List(ctx)
	if err != nil {
		return []skills.Finding{{Level: "WARN", Name: name, Detail: "no machine was checked: " + err.Error()}}
	}
	if len(all) == 0 {
		return []skills.Finding{{Level: "INFO", Name: name, Detail: "there is no Podman machine. Where Podman runs without one (Linux), pass its storage folder with --root"}}
	}
	var out []skills.Finding
	for _, machine := range all {
		where := "Podman machine " + machine.Name
		if !machine.Running {
			out = append(out, skills.Finding{Level: "WARN", Name: name, Detail: where + ": not running, so not checked; start it and run this again"})
			continue
		}
		scan, entries, err := read(ctx, m.Skills(machine.Name), x, false)
		found := append(skills.ScanFindings(where, scan, incidents), skills.SourceFindings(where, entries, x)...)
		if err != nil {
			out = append(out, skills.Finding{Level: "WARN", Name: name, Detail: where + ": " + err.Error() + "; not checked to the end"})
			// Half a scan can find something. It cannot find that nothing is there.
			found = slices.DeleteFunc(found, func(f skills.Finding) bool { return f.Level != "WARN" })
		}
		out = append(out, found...)
	}
	return out
}

func coverage(o options) string {
	not := []string{"skills outside the agents' folders and the projects Claude Code recorded (add one with --root)", "other users of this machine", "packages in node_modules and Python environments", ".git folders", "the Windows side when run in WSL, and WSL when run in Windows"}
	if !o.upstream {
		not = append(not, "whether the files are what their repository published (--upstream, uses the network)")
	}
	if !o.podman {
		not = append(not, "Podman machines (--podman)")
	}
	return "not checked: " + strings.Join(not, "; ") + ". Only the incidents named above are known here: no WARN is not a clean bill of health."
}

// helpText is the doctor's documentation: the code is the spec (ADR-0092), so
// it lives here and not in a hand-written page.
const helpText = `skills-doctor checks the agent skills installed on this machine against
reviewed records of attacks on published skills (skills.sh and the like). It
reads and never writes, it never runs what it reads, and it removes nothing.

` + usage + `

  --upstream    also compare every installed skill with the history of the
                GitHub repository its lock file names (uses the network and
                your git access; fetches into a temporary folder)
  --podman      also check every running Podman machine: its own disk and the
                layers and volumes of its images and containers. It never starts
                or stops a machine; one that is stopped gets a WARN
  --root <dir>  also check the skills below this folder, a mounted backup for
                one (repeat it for more)
  --home <dir>  check another home folder (default: the current user's)
  --source <dir>
                the tools/skills-doctor folder; when this binary was not built
                from it, warn (skills-build) and check nothing

What it reads by default, with no network:
  - ~/.x, ~/.config/x and ~/.local/share/x that have a skills, plugins or
    extensions folder in them or one level below
  - the projects in Claude Code's .claude.json files, but never a filesystem
    root, the home folder or a network share recorded there
  A folder with a SKILL.md is a skill: every file in it is read, node_modules
  too, but not .git. Outside a skill, node_modules, .venv and site-packages are
  not entered. Links to other folders are followed, but never to a filesystem
  root, the home folder or a network share (one that is mounted is a folder like
  any other).
  - the lock files of the skills CLI (.skill-lock.json, skills-lock.json)

What it reports:
  skills-incident    the records this binary has; WARN when one is past its
                     review date
  skills-indicator   WARN: a file of a skill matches a record: its hash, a
                     string, a path, or a publisher it names. A text about the
                     attack matches too, so read the file before you act
  skills-source      WARN: a lock file names a malicious publisher
  skills-upstream    WARN: a file is in no commit of the recorded repository,
                     or the repository could not be read. OK says the files are
                     what that repository published, not that it is honest.
                     Skipped: __pycache__ and .remember, written by use
  skills-unrecorded  INFO: skills in ~/.agents/skills with no lock entry
  skills-unread      WARN: a part of a skill, a lock file or a .claude.json that
                     could not be read. Not read is not clean
  skills-unsearched  INFO: folders that could not be read, so not searched
  skills-coverage    INFO: what this run did not check
Exit: 0 no WARN, 1 a WARN, 2 wrong arguments or a scan that did not finish.

The records are tools/skills-doctor/internal/skills/incidents/*.json. For a new
attack, add a file there from its primary source and run just
skills-doctor-build; no code changes.
`
