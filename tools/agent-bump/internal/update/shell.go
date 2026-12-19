package update

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/hironow/dotfiles/tools/agent-bump/internal/bump"

	json "github.com/goccy/go-json/v2"
)

// App reads through the ports, asks the core, and writes through the ports.
type App struct {
	Releases Releases
	Registry Registry
	Repo     Repo
	Machine  Machine
}

func (a App) load() (map[string]string, bump.Declarations, error) {
	paths := bump.DeclarationFiles()
	files := make(map[string]string, len(paths))
	for _, p := range paths {
		content, err := a.Repo.Read(p)
		if err != nil {
			return nil, bump.Declarations{}, err
		}
		files[p] = content
	}
	d, err := decodeDeclarations(files)
	return files, d, err
}

// Preview describes the local plan. It does not resolve a tag, run a baseline or install anything.
func (a App) Preview(w io.Writer, name, version string) error {
	_, d, err := a.load()
	if err != nil {
		return err
	}
	it, err := bump.Resolve(d, name)
	if err != nil {
		return err
	}
	plan, err := bump.PlanPreview(it, version)
	if err != nil {
		return err
	}
	if plan.Noop {
		fmt.Fprintf(w, "No change: %s is already at %s.\n", name, plan.To)
		return nil
	}
	fmt.Fprintf(w, "Dry run: would update %s from %s to %s.\n", name, plan.From, plan.To)
	for _, p := range plan.Paths {
		fmt.Fprintf(w, "  candidate declaration: %s\n", p)
	}
	fmt.Fprintln(w, "No upstream lookup, installation or verification performed.")
	return nil
}

// ResolveEGM validates the latest release for one deploy without moving any pins.
func (a App) ResolveEGM(ctx context.Context) (bump.Target, error) {
	_, d, err := a.load()
	if err != nil {
		return bump.Target{}, err
	}
	it, err := bump.Resolve(d, "egm")
	if err != nil {
		return bump.Target{}, err
	}
	t, up, err := a.target(ctx, it, "")
	if err != nil {
		return bump.Target{}, err
	}
	if err := bump.Check(it, t, up); err != nil {
		return bump.Target{}, err
	}
	return t, nil
}

// Bump moves one declared item to version ("" means the newest).
func (a App) Bump(ctx context.Context, name, version string) (bump.Result, error) {
	files, d, err := a.load()
	if err != nil {
		return bump.Result{}, err
	}
	it, err := bump.Resolve(d, name)
	if err != nil {
		return bump.Result{}, err
	}
	if bump.ModeFor(it.Kind) == bump.AdvanceUpstreamHead {
		return a.bumpSkill(ctx, it, version)
	}
	t, up, err := a.target(ctx, it, version)
	if err != nil {
		return bump.Result{}, err
	}
	if err := bump.Check(it, t, up); err != nil {
		return bump.Result{}, err
	}
	if bump.AlreadyAt(it, t) {
		return bump.CurrentResult(it, t), nil
	}
	res, out, err := bump.PlanBump(it, t, files)
	if err != nil {
		return bump.Result{}, err
	}
	if err := a.Machine.Baseline(ctx, it); err != nil {
		return bump.Result{}, fmt.Errorf("the check is red before any change, so a bump could not be verified: %w", err)
	}
	var written []string
	for _, p := range res.Changed {
		if err := a.Repo.Write(p, out[p]); err != nil {
			return bump.Result{}, errors.Join(err, a.restore(ctx, it, files, out, written))
		}
		written = append(written, p)
	}
	err = a.Machine.Install(ctx, it, t)
	if err == nil {
		err = a.Machine.Verify(ctx, it, t)
	}
	if err != nil {
		return bump.Result{}, errors.Join(err, a.restore(ctx, it, files, out, written))
	}
	return res, nil
}

// restore writes back what the bump read, then reinstalls it, so the machine
// follows the declarations again (ADR 0074 D5). A file that no longer holds
// exactly what the bump wrote was edited while the installers ran: it is kept,
// and nothing is reinstalled from a declaration that was not restored (ADR 0075).
func (a App) restore(ctx context.Context, it bump.Item, files, out map[string]string, written []string) error {
	var restored, kept []string
	var errs []error
	for _, p := range written {
		now, err := a.Repo.Read(p)
		switch {
		case err != nil:
			errs = append(errs, err)
		case bump.KeepOnRollback(now, out[p]):
			kept = append(kept, p)
		default:
			errs = append(errs, a.Repo.Write(p, files[p]))
			restored = append(restored, p)
		}
	}
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("could not restore %s: %w", strings.Join(written, ", "), err)
	}
	reinstall, err := bump.ReinstallAfterRollback(kept, restored)
	if !reinstall {
		return err
	}
	if err := a.Machine.Install(ctx, it, bump.Target{Version: it.Current, Commit: it.Commit}); err != nil {
		return fmt.Errorf("restored %s, but reinstalling %s failed: %w", strings.Join(restored, ", "), bump.Shown(it.Current), err)
	}
	return fmt.Errorf("restored %s and reinstalled %s", strings.Join(restored, ", "), bump.Shown(it.Current))
}

func (a App) bumpSkill(ctx context.Context, it bump.Item, version string) (bump.Result, error) {
	if err := bump.CheckVersion(it, version); err != nil {
		return bump.Result{}, err
	}
	// skills_lock.py writes the record's new hash; the CLI cannot move a
	// skill back, so nothing here is restored on failure.
	if err := a.Machine.Install(ctx, it, bump.Target{}); err != nil {
		return bump.Result{}, err
	}
	// Report what the declaration says now, not what was hoped for.
	_, d, err := a.load()
	if err != nil {
		return bump.Result{}, err
	}
	now, err := bump.Resolve(d, it.Name)
	if err != nil {
		return bump.Result{}, err
	}
	return bump.SkillResult(it, now), nil
}

// target resolves the version argument and gathers the upstream facts.
func (a App) target(ctx context.Context, it bump.Item, version string) (bump.Target, bump.Upstream, error) {
	var up bump.Upstream
	if it.Kind == bump.PiPackage {
		latest, all, err := a.Registry.Versions(ctx, it.Name)
		if err != nil {
			return bump.Target{}, up, err
		}
		up.NpmVersions = all
		return bump.TargetFor(it, version, latest), up, nil
	}
	latest := ""
	if version == "" {
		var err error
		if latest, err = a.Releases.Latest(ctx, it.Repo); err != nil {
			return bump.Target{}, up, err
		}
	}
	t := bump.TargetFor(it, version, latest)
	commit, err := a.Releases.Commit(ctx, it.Repo, t.Version)
	if err != nil {
		return t, up, fmt.Errorf("%s: no tag %s in %s: %w", it.Name, t.Version, it.Repo, err)
	}
	up.TagExists, t.Commit = true, commit
	manifest, err := a.Releases.File(ctx, it.Repo, t.Version, ".claude-plugin/marketplace.json")
	if err != nil {
		return t, up, err
	}
	var m struct {
		Plugins []struct {
			Name    string `json:"name"`
			Version string `json:"version"`
			Source  any    `json:"source"` // a path, or an object for a remote source
		} `json:"plugins"`
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		return t, up, fmt.Errorf("%s@%s marketplace.json: %w", it.Repo, t.Version, err)
	}
	up.PluginVersions = map[string]string{}
	for _, p := range m.Plugins {
		version := p.Version
		// Without a version in the marketplace entry, a plugin in this repo
		// carries it in its own plugin.json (EGM does).
		if dir, local := p.Source.(string); bump.NeedsPluginManifest(version, local) {
			if version, err = a.pluginVersion(ctx, it.Repo, t.Version, dir); err != nil {
				return t, up, err
			}
		}
		up.PluginVersions[p.Name] = version
	}
	if it.Kind == bump.EGM {
		if up.RequiredPaths, err = a.Machine.EGMRequiredPaths(ctx); err != nil {
			return t, up, err
		}
		tree, err := a.Releases.Tree(ctx, it.Repo, t.Version)
		if err != nil {
			return t, up, err
		}
		up.TreePaths = bump.FilePaths(tree)
	}
	return t, up, nil
}

func (a App) pluginVersion(ctx context.Context, repo, ref, dir string) (string, error) {
	file := path.Join(dir, ".claude-plugin", "plugin.json")
	raw, err := a.Releases.File(ctx, repo, ref, file)
	if err != nil {
		return "", err
	}
	var p struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return "", fmt.Errorf("%s@%s %s: %w", repo, ref, file, err)
	}
	return p.Version, nil
}

// Table lists every declared item with its newest version. One item that
// cannot be looked up gets a note instead of failing the whole table.
func (a App) Table(ctx context.Context) ([]bump.Row, error) {
	_, d, err := a.load()
	if err != nil {
		return nil, err
	}
	type treeResult struct {
		dirs map[string]string
		note string
	}
	trees := map[string]treeResult{}
	var rows []bump.Row
	for _, it := range d.Items {
		var r bump.Row
		switch it.Kind {
		case bump.Marketplace, bump.EGM:
			latest, err := a.Releases.Latest(ctx, it.Repo)
			r = bump.VersionRow(it, latest, errNote(err), err == nil)
		case bump.PiPackage:
			latest, _, err := a.Registry.Versions(ctx, it.Name)
			r = bump.VersionRow(it, latest, errNote(err), err == nil)
		case bump.Skill:
			tree, ok := trees[it.Repo]
			if !ok {
				dirs, lookupErr := a.dirSHAs(ctx, it.Repo)
				tree = treeResult{dirs: dirs, note: errNote(lookupErr)}
				trees[it.Repo] = tree
			}
			sha, found := tree.dirs[bump.SkillDir(it)]
			r = bump.SkillRow(it, sha, found, tree.note)
		}
		rows = append(rows, r)
	}
	return rows, nil
}

func (a App) dirSHAs(ctx context.Context, repo string) (map[string]string, error) {
	tree, err := a.Releases.Tree(ctx, repo, "HEAD")
	if err != nil {
		return nil, err
	}
	return bump.DirHashes(tree), nil
}

func errNote(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
