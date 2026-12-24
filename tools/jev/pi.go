package main

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	json "github.com/goccy/go-json"

	"github.com/hironow/dotfiles/tools/jev/internal/piagent"
)

const (
	// piTimeout bounds one `pi` call: an install fetches a package.
	piTimeout = 20 * time.Minute
	// gitTimeout bounds one git call on the EGM checkout.
	gitTimeout = 2 * time.Minute
	// rtkTimeout bounds `rtk init`, which writes one file.
	rtkTimeout = 2 * time.Minute
)

const piUsage = `usage: jev pi install [--egm-only] | verify-egm [<dir>] |
            egm-release --json | egm-required-paths | refresh-rtk`

// runPi puts the Pi home in order, and answers the questions `just deploy` and
// `just agent-bump egm` ask about the EGM bundle.
func (w World) runPi(argv []string) int {
	if len(argv) == 0 {
		fmt.Fprintln(w.Err, piUsage)
		return 2
	}
	rest := argv[1:] //nolint:gosec // G602: the empty command line returned above, so argv holds a word.
	switch argv[0] { //nolint:gosec // G602: the empty command line returned above, so argv holds a word.
	case "install":
		egmOnly := false
		for _, arg := range rest {
			if arg != "--egm-only" {
				fmt.Fprintln(w.Err, piUsage)
				return 2
			}
			egmOnly = true
		}
		if err := w.installPi(w.piHome(), egmOnly); err != nil {
			fmt.Fprintf(w.Err, "Pi extension setup failed: %v\n", err)
			return 1
		}
		return 0
	case "verify-egm":
		root := filepath.Join(w.piHome(), filepath.FromSlash(piagent.EGMRelative))
		if len(rest) == 1 {
			root = rest[0]
		} else if len(rest) > 1 {
			fmt.Fprintln(w.Err, piUsage)
			return 2
		}
		if err := w.verifyEGM(root); err != nil {
			fmt.Fprintf(w.Err, "Pi extension setup failed: %v\n", err)
			return 1
		}
		return 0
	case "egm-release":
		if len(rest) != 1 || rest[0] != "--json" {
			fmt.Fprintln(w.Err, piUsage)
			return 2
		}
		tag, commit, err := piagent.Release(w.Environ)
		if err != nil {
			fmt.Fprintf(w.Err, "jev: %v\n", err)
			return 1
		}
		// Say where the release came from: a caller that only follows what
		// deploy resolved must be able to tell that apart from the pin.
		from := "pinned"
		if _, _, given, _ := piagent.DeployRelease(w.Environ); given {
			from = "deploy"
		}
		encoded, err := json.Marshal(map[string]string{
			"tag": tag, "commit": commit, "from": from, "relative": piagent.EGMRelative,
		})
		if err != nil {
			fmt.Fprintf(w.Err, "jev: %v\n", err)
			return 1
		}
		fmt.Fprintln(w.Out, string(encoded))
		return 0
	case "egm-required-paths":
		for _, path := range piagent.RequiredPaths() {
			fmt.Fprintln(w.Out, path)
		}
		return 0
	case "refresh-rtk":
		if err := w.refreshRtk(); err != nil {
			fmt.Fprintf(w.Err, "jev: %v\n", err)
			return 1
		}
		return 0
	}
	fmt.Fprintln(w.Err, piUsage)
	return 2
}

// piInstall is the one install run's subject: the sources to put in place, the
// settings file they are recorded in, and the EGM bundle they point at.
type piInstall struct {
	egmSource    string
	settingsPath string
	configured   []string
	sources      []string
	wantEGM      bool
	oldEGM       []string
	bundle       string
	env          map[string]string
}

// installPi installs the declared Pi packages and places the extensions and
// agents this checkout owns. One extension that cannot be placed does not hold
// back the others: the refusals are collected and reported at the end.
func (w World) installPi(agentDir string, egmOnly bool) error {
	install, err := w.readPiInstall(agentDir, egmOnly)
	if err != nil {
		return err
	}
	if err := w.guardEGMBundle(install); err != nil {
		return err
	}
	if err := w.installPiSources(install, egmOnly); err != nil {
		return err
	}
	if err := w.recoverLostPackages(install, agentDir); err != nil {
		return err
	}
	// `pi` rewrote settings.json above (removals, installs); edit it last so
	// this stays the final word on the telemetry keys.
	if err := w.writeTelemetry(install.settingsPath); err != nil {
		return err
	}
	refused, err := w.placeOwnExtensions(agentDir, egmOnly)
	if err != nil {
		return err
	}
	if err := w.renderAgents(agentDir, egmOnly); err != nil {
		return err
	}
	if install.wantEGM {
		if err := w.placeEGMGuide(agentDir); err != nil {
			return err
		}
	}
	if len(refused) > 0 {
		return errors.New(strings.Join(refused, "; "))
	}
	return nil
}

// readPiInstall reads the pinned release, the Pi home's settings and the
// package manifest, and says what this run installs.
func (w World) readPiInstall(agentDir string, egmOnly bool) (piInstall, error) {
	tag, _, err := piagent.Release(w.Environ)
	if err != nil {
		return piInstall{}, err
	}
	egmSource := piagent.EGMPackage + "@" + tag
	settingsPath := filepath.Join(agentDir, "settings.json")
	settings, err := w.piSettings(settingsPath)
	if err != nil {
		return piInstall{}, err
	}
	configured := piagent.ConfiguredSources(settings)
	manifest, err := w.Files.Read(filepath.Join(w.Checkout, "dump", "harness", "pi-packages.json"))
	if err != nil {
		return piInstall{}, err
	}
	sources, err := piagent.Manifest([]byte(manifest), egmSource)
	if err != nil {
		return piInstall{}, err
	}
	wantEGM := slices.Contains(sources, egmSource)
	if egmOnly {
		if !wantEGM {
			return piInstall{}, errors.New("EGM is not declared")
		}
		sources = []string{egmSource}
	}
	absolute, err := filepath.Abs(agentDir)
	if err != nil {
		return piInstall{}, err
	}
	env := maps.Clone(w.Environ)
	env["PI_CODING_AGENT_DIR"] = absolute
	return piInstall{
		egmSource:    egmSource,
		settingsPath: settingsPath,
		configured:   configured,
		sources:      sources,
		wantEGM:      wantEGM,
		oldEGM:       piagent.OldEGM(configured, egmSource),
		bundle:       filepath.Join(agentDir, filepath.FromSlash(piagent.EGMRelative)),
		env:          env,
	}, nil
}

// guardEGMBundle refuses an EGM bundle that this run must not write over.
func (w World) guardEGMBundle(install piInstall) error {
	switch {
	case install.wantEGM && len(install.oldEGM) > 0 && w.there(install.bundle):
		// `just agent-bump egm` moved the pin: never replace a bundle that
		// holds local edits.
		return w.egmClean(install.bundle)
	case install.wantEGM && w.there(install.bundle):
		return w.verifyEGM(install.bundle)
	}
	return nil
}

// installPiSources retires what the manifest dropped and installs what it
// declares, replacing a configured pin that moved.
func (w World) installPiSources(install piInstall, egmOnly bool) error {
	if !egmOnly {
		for _, retired := range piagent.RetiredConfigured(install.configured) {
			// The bare name also retires a pin such as npm:pi-web-access@0.37.0.
			if err := w.pi(install.env, "remove", retired); err != nil {
				return err
			}
		}
	}
	for _, source := range install.sources {
		if slices.Contains(install.configured, source) &&
			(source != install.egmSource || w.Files.IsDir(install.bundle)) {
			continue
		}
		// A changed pin (added, moved or dropped) replaces the configured one.
		for _, replaced := range piagent.ReplacedSources(source, install.configured,
			install.oldEGM, install.egmSource) {
			if err := w.pi(install.env, "remove", replaced); err != nil {
				return err
			}
		}
		if err := w.pi(install.env, "install", source); err != nil {
			return err
		}
	}
	if install.wantEGM {
		return w.verifyEGM(install.bundle)
	}
	return nil
}

// recoverLostPackages reconciles a settings entry whose installed files were
// lost; it does not update healthy unpinned packages just because
// `just deploy` ran again.
func (w World) recoverLostPackages(install piInstall, agentDir string) error {
	npm := filepath.Join(agentDir, "npm", "node_modules")
	lost := false
	for _, source := range install.sources {
		name := piagent.NpmName(source)
		if name != "" && !w.Files.IsDir(filepath.Join(npm, filepath.FromSlash(name))) {
			lost = true
		}
	}
	if !lost {
		return nil
	}
	if err := w.pi(install.env, "update", "--extensions"); err != nil {
		return err
	}
	if install.wantEGM {
		// Recovery also reconciles pinned git packages.
		return w.verifyEGM(install.bundle)
	}
	return nil
}

// placeOwnExtensions places the extensions this checkout owns and retires the
// ones it dropped, and reports what it refused to touch.
func (w World) placeOwnExtensions(agentDir string, egmOnly bool) ([]string, error) {
	if egmOnly {
		return nil, nil
	}
	names, err := w.extensionNames()
	if err != nil {
		return nil, err
	}
	var refused []string
	for _, name := range names {
		if err := w.placeExtension(agentDir, name); err != nil {
			refused = append(refused, err.Error())
		}
	}
	left, err := w.retireExtensions(agentDir, names)
	if err != nil {
		return nil, err
	}
	return append(refused, left...), nil
}

// there says whether anything at all sits at a path, a link included.
func (w World) there(path string) bool {
	if w.Files.IsDir(path) || w.Files.IsFile(path) {
		return true
	}
	placed, err := w.Files.Placed(path, "")
	return err == nil && placed.Link
}

// piSettings reads the Pi settings; a home without them starts empty.
func (w World) piSettings(path string) (map[string]any, error) {
	settings := map[string]any{}
	if !w.Files.IsFile(path) {
		return settings, nil
	}
	text, err := w.Files.Read(path)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal([]byte(text), &settings); err != nil {
		return nil, err
	}
	return settings, nil
}

// writeTelemetry turns Pi's own metrics off, and writes nothing when they are
// already off.
func (w World) writeTelemetry(path string) error {
	settings, err := w.piSettings(path)
	if err != nil {
		return err
	}
	edits := piagent.TelemetryEdits(settings)
	if len(edits) == 0 {
		return nil
	}
	for key, value := range edits {
		settings[key] = value
	}
	encoded, err := json.MarshalIndent(settings, "", "  ")
	if err != nil {
		return err
	}
	return w.Files.Write(path, string(encoded)+"\n")
}

// pi runs one `pi` command in the Pi home this install is working on.
func (w World) pi(env map[string]string, args ...string) error {
	exe, found := w.Host.Look("pi")
	if !found {
		return errors.New("pi is not installed")
	}
	fmt.Fprintf(w.Err, "==> pi %s\n", strings.Join(args, " "))
	result, err := w.Host.Run(append([]string{exe}, args...), env, "", piTimeout)
	if err != nil {
		return fmt.Errorf("pi %s: %w", strings.Join(args, " "), err)
	}
	if result.Code != 0 {
		return fmt.Errorf("pi %s failed (%d): %s", strings.Join(args, " "),
			result.Code, strings.TrimSpace(result.Stderr+result.Stdout))
	}
	return nil
}

// gitOut is the output of one git command on a checkout.
func (w World) gitOut(root string, args ...string) (string, error) {
	exe, found := w.Host.Look("git")
	if !found {
		return "", errors.New("git is not installed")
	}
	command := append([]string{exe, "-C", root}, args...)
	result, err := w.Host.Run(command, w.Environ, "", gitTimeout)
	if err != nil {
		return "", err
	}
	if result.Code != 0 {
		return "", fmt.Errorf("git %s failed in %s: %s", args[0], root,
			strings.TrimSpace(result.Stderr))
	}
	return result.Stdout, nil
}

// egmClean refuses a checkout that is not ours or holds local edits.
func (w World) egmClean(root string) error {
	if err := w.managedCheckout(root); err != nil {
		return err
	}
	// Ignored files count too: an ignored extra skill can still be discovered.
	out, err := w.gitOut(root, "status", "--porcelain=v1", "--untracked-files=all", "--ignored")
	if err != nil {
		return err
	}
	if strings.TrimSpace(out) != "" {
		return fmt.Errorf("EGM checkout has local changes: %s; preserve your changes "+
			"and resolve it before installing (no reset applied)", root)
	}
	return nil
}

func (w World) managedCheckout(root string) error {
	placed, err := w.Files.Placed(root, "")
	if err == nil && placed.Link {
		return fmt.Errorf("EGM is not a managed git checkout: %s", root)
	}
	if !w.Files.IsDir(filepath.Join(root, ".git")) {
		return fmt.Errorf("EGM is not a managed git checkout: %s", root)
	}
	return nil
}

// verifyEGM accepts only the approved complete checkout, and never repairs over
// local edits.
func (w World) verifyEGM(root string) error {
	_, commit, err := piagent.Release(w.Environ)
	if err != nil {
		return err
	}
	if err := w.managedCheckout(root); err != nil {
		return err
	}
	for _, path := range piagent.RequiredPaths() {
		if !w.Files.IsFile(filepath.Join(root, filepath.FromSlash(path))) {
			return fmt.Errorf("EGM bundle is incomplete: %s",
				filepath.Join(root, filepath.FromSlash(path)))
		}
	}
	if err := w.egmClean(root); err != nil {
		return err
	}
	head, err := w.gitOut(root, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	if strings.TrimSpace(head) != commit {
		return fmt.Errorf("EGM checkout has the wrong revision: %s; preserve your "+
			"changes and resolve it before installing (no reset applied)", root)
	}
	flags, err := w.gitOut(root, "ls-files", "-v", "-z")
	if err != nil {
		return err
	}
	for _, record := range strings.Split(flags, "\x00") {
		if record != "" && record[0] != 'H' {
			return fmt.Errorf("EGM checkout has an unsafe index state: %s; "+
				"sparse/skip-worktree and assume-unchanged entries are not accepted", root)
		}
	}
	return nil
}

// placeEGMGuide puts this checkout's EGM guide into the Pi home and points the
// Pi context file at it, replacing only our own block.
func (w World) placeEGMGuide(agentDir string) error {
	guide := filepath.Join(agentDir, "docs", "agents", "egm.md")
	source, err := w.Files.Read(filepath.Join(w.Checkout, "ROOT_AGENTS_docs_agents_egm.md"))
	if err != nil {
		return err
	}
	wanted := piagent.EGMGuideMarker + source
	placed, err := w.Files.Placed(guide, "")
	if err != nil {
		return err
	}
	if placed.Link || (placed.File && !strings.HasPrefix(placed.Text, piagent.EGMGuideMarker)) {
		return fmt.Errorf("refusing to replace user EGM guide: %s", guide)
	}
	// Follow Pi's documented precedence; an override must not hide our pointer.
	context := filepath.Join(agentDir, "AGENTS.md")
	for _, name := range []string{"AGENTS.override.md", "AGENTS.md", "AGENTS.MD", "CLAUDE.md", "CLAUDE.MD"} {
		candidate := filepath.Join(agentDir, name)
		if w.there(candidate) {
			context = candidate
			break
		}
	}
	at, err := w.Files.Placed(context, "")
	if err != nil {
		return err
	}
	if at.Link {
		return fmt.Errorf("refusing to edit symlinked Pi context: %s", context)
	}
	absolute, err := filepath.Abs(guide)
	if err != nil {
		return err
	}
	rendered, err := piagent.EGMContext(at.Text, filepath.ToSlash(absolute))
	if err != nil {
		return err
	}
	if !placed.File || placed.Text != wanted {
		if err := w.Files.Write(guide, wanted); err != nil {
			return err
		}
	}
	if rendered != at.Text {
		return w.Files.Write(context, rendered)
	}
	return nil
}

// extensionNames are the extensions this checkout owns.
func (w World) extensionNames() ([]string, error) {
	names, err := w.Files.List(filepath.Join(w.Checkout, "config", "pi", "extensions"))
	if err != nil {
		return nil, err
	}
	owned := make([]string, 0, len(names))
	for _, name := range names {
		if strings.HasSuffix(name, ".ts") {
			owned = append(owned, name)
		}
	}
	return owned, nil
}

// placeExtension puts one extension into the Pi home. A person's file is never
// replaced: the refusal is returned, and the other extensions are still placed.
func (w World) placeExtension(agentDir, name string) error {
	source := filepath.Join(w.Checkout, "config", "pi", "extensions", name)
	destination := filepath.Join(agentDir, "extensions", name)
	text, err := w.Files.Read(source)
	if err != nil {
		return err
	}
	placed, err := w.Files.Placed(destination, source)
	if err != nil {
		return err
	}
	symlinks := w.Platform != "windows"
	switch piagent.Placement(text, placed, symlinks) {
	case piagent.Keep:
		return nil
	case piagent.Refuse:
		what := "user extension"
		if placed.Link {
			what = "unrelated extension symlink"
		}
		return fmt.Errorf("refusing to replace %s: %s (not applied)", what, destination)
	case piagent.TakeOver:
		if err := w.Files.Remove(destination); err != nil {
			return err
		}
		if symlinks {
			return w.Files.Link(source, destination)
		}
	case piagent.Place:
		if symlinks {
			return w.Files.Link(source, destination)
		}
	case piagent.Refresh:
	}
	// Native Windows links need developer mode or elevation, so a copy stands
	// in for the link there, and a copy of ours is refreshed everywhere.
	return w.Files.Copy(source, destination)
}

// retireExtensions removes the extensions we placed whose source is gone. One
// that cannot be checked or removed is kept, because it may be a person's file,
// and reported; the others are still handled.
func (w World) retireExtensions(agentDir string, current []string) ([]string, error) {
	target := filepath.Join(agentDir, "extensions")
	if !w.Files.IsDir(target) {
		return nil, nil
	}
	names, err := w.Files.List(target)
	if err != nil {
		return nil, err
	}
	var failed []string
	for _, name := range names {
		if !strings.HasSuffix(name, ".ts") || slices.Contains(current, name) {
			continue
		}
		destination := filepath.Join(target, name)
		source := filepath.Join(w.Checkout, "config", "pi", "extensions", name)
		placed, err := w.Files.Placed(destination, source)
		if err != nil {
			failed = append(failed, fmt.Sprintf("could not check or remove %s: %v", destination, err))
			continue
		}
		if !placed.Link && !placed.File {
			continue
		}
		if !piagent.RetiredExtension(placed, strings.TrimSuffix(name, ".ts")) {
			continue
		}
		if err := w.Files.Remove(destination); err != nil {
			failed = append(failed, fmt.Sprintf("could not check or remove %s: %v", destination, err))
			continue
		}
		fmt.Fprintf(w.Err, "==> Removed retired Pi extension %s\n", destination)
	}
	return failed, nil
}

// renderAgents writes each agent with this program's own path, so the same
// agents work on every OS without a shell or a fixed home. A file we wrote is
// refreshed on every run; a file the person owns is never replaced.
func (w World) renderAgents(agentDir string, egmOnly bool) error {
	names, err := w.Files.List(filepath.Join(w.Checkout, "config", "pi", "agents"))
	if err != nil {
		return err
	}
	for _, name := range names {
		if !strings.HasSuffix(name, ".md") {
			continue
		}
		stem := strings.TrimSuffix(name, ".md")
		if egmOnly && stem != "egm-reviewer" {
			continue
		}
		template, err := w.Files.Read(filepath.Join(w.Checkout, "config", "pi", "agents", name))
		if err != nil {
			return err
		}
		marker := piagent.AgentMarkerFor(stem)
		rendered := piagent.RenderAgent(template, w.Self, "codex-exec", marker)
		destination := filepath.Join(agentDir, "agents", name)
		placed, err := w.Files.Placed(destination, "")
		if err != nil {
			return err
		}
		if placed.Link || placed.File {
			if !strings.Contains(placed.Text, marker) {
				return fmt.Errorf("refusing to replace user agent: %s", destination)
			}
			if placed.Text == rendered {
				continue
			}
		}
		if err := w.Files.Write(destination, rendered); err != nil {
			return err
		}
	}
	return nil
}

var rtkVersion = regexp.MustCompile(`\d+\.\d+\.\d+`)

// refreshRtk re-vendors rtk's own Pi extension from the installed rtk. The
// installed rtk writes it into a throwaway Pi home; the header of our copy
// stays, with its version bumped, and the body below the sentinel is replaced
// by the new upstream file, verbatim.
func (w World) refreshRtk() error {
	target := filepath.Join(w.Checkout, "config", "pi", "extensions", "rtk.ts")
	current, err := w.Files.Read(target)
	if err != nil {
		return err
	}
	exe, found := w.Host.Look("rtk")
	if !found {
		return errors.New("rtk is not installed")
	}
	result, err := w.Host.Run([]string{exe, "--version"}, w.Environ, "", rtkTimeout)
	if err != nil {
		return err
	}
	version := rtkVersion.FindString(result.Stdout)
	if result.Code != 0 || version == "" {
		return fmt.Errorf("cannot read rtk's version from %q", result.Stdout)
	}
	dir, remove, err := w.Files.TempDir("jev-rtk")
	if err != nil {
		return err
	}
	defer remove()
	env := maps.Clone(w.Environ)
	env["PI_CODING_AGENT_DIR"] = dir
	env["RTK_TELEMETRY_DISABLED"] = "1"
	init, err := w.Host.Run([]string{exe, "init", "-g", "--agent", "pi"}, env, "", rtkTimeout)
	if err != nil {
		return err
	}
	if init.Code != 0 {
		return fmt.Errorf("rtk init failed (%d): %s", init.Code, strings.TrimSpace(init.Stderr))
	}
	upstream, err := w.Files.Read(filepath.Join(dir, "extensions", "rtk.ts"))
	if err != nil {
		return err
	}
	vendored, err := piagent.Vendored(current, version, upstream)
	if err != nil {
		return err
	}
	if err := w.Files.Write(target, vendored); err != nil {
		return err
	}
	fmt.Fprintf(w.Out, "config/pi/extensions/rtk.ts: rtk %s -> %s\n",
		piagent.VendoredVersion(current), version)
	return nil
}
