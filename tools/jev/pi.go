package main

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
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

// runPi puts the Pi home in order, and answers the questions `just deploy` and
// `just agent-bump egm` ask about the EGM bundle.
func (w World) runPi(argv []string) int {
	home := w.piHome()
	bundle := filepath.Join(home, filepath.FromSlash(piagent.EGMRelative))
	command, err := piagent.ParseCommand(argv, bundle)
	if err != nil {
		fmt.Fprintln(w.Err, err)
		return 2
	}
	switch command.Name {
	case "install":
		if err := w.installPi(home, command.EGMOnly); err != nil {
			fmt.Fprintf(w.Err, "Pi extension setup failed: %v\n", err)
			return 1
		}
	case "verify-egm":
		if err := w.verifyEGM(command.Root); err != nil {
			fmt.Fprintf(w.Err, "Pi extension setup failed: %v\n", err)
			return 1
		}
	case "egm-release":
		return w.printEGMRelease()
	case "egm-required-paths":
		w.printRequiredPaths()
	case "refresh-rtk":
		if err := w.refreshRtk(); err != nil {
			fmt.Fprintf(w.Err, "jev: %v\n", err)
			return 1
		}
	}
	return 0
}

// printRequiredPaths writes the files an EGM bundle must hold, one per line.
func (w World) printRequiredPaths() {
	for _, path := range piagent.RequiredPaths() {
		fmt.Fprintln(w.Out, path)
	}
}

// printEGMRelease writes the release this checkout installs, as JSON.
func (w World) printEGMRelease() int {
	tag, commit, from, err := piagent.ReleaseFrom(w.Environ)
	if err != nil {
		fmt.Fprintf(w.Err, "jev: %v\n", err)
		return 1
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
}

// piInstall is the one install run's subject: the core's plan, and the paths
// and the environment the run needs to carry it out.
type piInstall struct {
	plan         piagent.InstallPlan
	settingsPath string
	bundle       string
	bundleThere  bool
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
	if err := w.installPiSources(install); err != nil {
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
	if install.plan.WantEGM {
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
// package manifest, and asks the core what this run installs.
func (w World) readPiInstall(agentDir string, egmOnly bool) (piInstall, error) {
	tag, _, err := piagent.Release(w.Environ)
	if err != nil {
		return piInstall{}, err
	}
	settingsPath := filepath.Join(agentDir, "settings.json")
	settings, err := w.piSettings(settingsPath)
	if err != nil {
		return piInstall{}, err
	}
	manifest, err := w.Files.Read(filepath.Join(w.Checkout, "dump", "harness", "pi-packages.json"))
	if err != nil {
		return piInstall{}, err
	}
	plan, err := piagent.PlanInstall([]byte(manifest), tag,
		piagent.ConfiguredSources(settings), egmOnly)
	if err != nil {
		return piInstall{}, err
	}
	absolute, err := filepath.Abs(agentDir)
	if err != nil {
		return piInstall{}, err
	}
	env := maps.Clone(w.Environ)
	env["PI_CODING_AGENT_DIR"] = absolute
	bundle := filepath.Join(agentDir, filepath.FromSlash(piagent.EGMRelative))
	return piInstall{
		plan:         plan,
		settingsPath: settingsPath,
		bundle:       bundle,
		bundleThere:  w.Files.IsDir(bundle),
		env:          env,
	}, nil
}

// guardEGMBundle carries out the check the core asks for before this run may
// write over an EGM bundle that is already in the Pi home.
func (w World) guardEGMBundle(install piInstall) error {
	switch piagent.GuardBundle(install.plan, w.there(install.bundle)) {
	case piagent.GuardClean:
		return w.egmClean(install.bundle)
	case piagent.GuardVerify:
		return w.verifyEGM(install.bundle)
	case piagent.GuardNone:
	}
	return nil
}

// installPiSources runs the `pi` calls the core's plan asks for.
func (w World) installPiSources(install piInstall) error {
	steps := piagent.InstallSteps(install.plan, install.bundleThere)
	for _, step := range steps {
		if err := w.pi(install.env, step...); err != nil {
			return err
		}
	}
	if install.plan.WantEGM {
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
	for _, name := range install.plan.NpmDirs {
		lost = lost || !w.Files.IsDir(filepath.Join(npm, filepath.FromSlash(name)))
	}
	if !lost {
		return nil
	}
	if err := w.pi(install.env, "update", "--extensions"); err != nil {
		return err
	}
	if install.plan.WantEGM {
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

// tool is the path of an installed command.
func (w World) tool(name string) (string, error) {
	exe, found := w.Host.Look(name)
	if !found {
		return "", fmt.Errorf("%s is not installed", name)
	}
	return exe, nil
}

// childFailed turns a child's non-zero exit into the error the operator is
// shown.
func childFailed(what string, code int, output string) error {
	if code == 0 {
		return nil
	}
	return fmt.Errorf("%s failed (%d): %s", what, code, strings.TrimSpace(output))
}

// pi runs one `pi` command in the Pi home this install is working on.
func (w World) pi(env map[string]string, args ...string) error {
	exe, err := w.tool("pi")
	if err != nil {
		return err
	}
	spoken := "pi " + strings.Join(args, " ")
	fmt.Fprintf(w.Err, "==> %s\n", spoken)
	result, err := w.Host.Run(append([]string{exe}, args...), env, "", piTimeout)
	if err != nil {
		return fmt.Errorf("%s: %w", spoken, err)
	}
	return childFailed(spoken, result.Code, result.Stderr+result.Stdout)
}

// gitOut is the output of one git command on a checkout.
func (w World) gitOut(root string, args ...string) (string, error) {
	exe, err := w.tool("git")
	if err != nil {
		return "", err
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
	required := piagent.RequiredPaths()
	if err := w.managedCheckout(root); err != nil {
		return err
	}
	for _, path := range required {
		whole := filepath.Join(root, filepath.FromSlash(path))
		if !w.Files.IsFile(whole) {
			return fmt.Errorf("EGM bundle is incomplete: %s", whole)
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
	if piagent.UnsafeIndex(flags) {
		return fmt.Errorf("EGM checkout has an unsafe index state: %s; "+
			"sparse/skip-worktree and assume-unchanged entries are not accepted", root)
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
	if !piagent.OwnGuide(placed) {
		return fmt.Errorf("refusing to replace user EGM guide: %s", guide)
	}
	context := w.piContext(agentDir)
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
	if placed.Text != wanted {
		if err := w.Files.Write(guide, wanted); err != nil {
			return err
		}
	}
	if rendered != at.Text {
		return w.Files.Write(context, rendered)
	}
	return nil
}

// piContext is the Pi context file our pointer goes in: the first of Pi's own
// context names that is there, and AGENTS.md when none is.
func (w World) piContext(agentDir string) string {
	names := piagent.ContextNames()
	context := filepath.Join(agentDir, "AGENTS.md")
	for _, name := range names {
		candidate := filepath.Join(agentDir, name)
		if w.there(candidate) {
			return candidate
		}
	}
	return context
}

// extensionNames are the extensions this checkout owns.
func (w World) extensionNames() ([]string, error) {
	names, err := w.Files.List(filepath.Join(w.Checkout, "config", "pi", "extensions"))
	if err != nil {
		return nil, err
	}
	return piagent.OwnExtensions(names), nil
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
	symlinks := piagent.Symlinks(w.Platform)
	switch piagent.Placement(text, placed, symlinks) {
	case piagent.Keep:
		return nil
	case piagent.Refuse:
		return fmt.Errorf("refusing to replace %s: %s (not applied)",
			piagent.RefusedKind(placed), destination)
	case piagent.TakeOver:
		if err := w.Files.Remove(destination); err != nil {
			return err
		}
		return w.placeFile(source, destination, symlinks)
	case piagent.Place:
		return w.placeFile(source, destination, symlinks)
	case piagent.Refresh:
	}
	return w.Files.Copy(source, destination)
}

// placeFile makes the new file. Native Windows links need developer mode or
// elevation, so a copy stands in for the link there.
func (w World) placeFile(source, destination string, symlinks bool) error {
	if symlinks {
		return w.Files.Link(source, destination)
	}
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
	candidates := piagent.RetireCandidates(names, current)
	var failed []string
	for _, name := range candidates {
		destination := filepath.Join(target, name)
		source := filepath.Join(w.Checkout, "config", "pi", "extensions", name)
		placed, err := w.Files.Placed(destination, source)
		if err != nil {
			failed = append(failed, fmt.Sprintf("could not check or remove %s: %v", destination, err))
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

// renderAgents writes the agents this run renders.
func (w World) renderAgents(agentDir string, egmOnly bool) error {
	dir := filepath.Join(w.Checkout, "config", "pi", "agents")
	names, err := w.Files.List(dir)
	if err != nil {
		return err
	}
	todo := piagent.AgentsToRender(names, egmOnly)
	for _, name := range todo {
		if err := w.renderAgent(dir, agentDir, name); err != nil {
			return err
		}
	}
	return nil
}

// renderAgent writes one agent with this program's own path, so the same agents
// work on every OS without a shell or a fixed home. A file we wrote is
// refreshed on every run; a file the person owns is never replaced.
func (w World) renderAgent(dir, agentDir, name string) error {
	template, err := w.Files.Read(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	marker := piagent.AgentMarkerFor(strings.TrimSuffix(name, ".md"))
	rendered := piagent.RenderAgent(template, w.Self, "codex-exec", marker)
	destination := filepath.Join(agentDir, "agents", name)
	placed, err := w.Files.Placed(destination, "")
	if err != nil {
		return err
	}
	if !piagent.OwnAgent(placed, marker) {
		return fmt.Errorf("refusing to replace user agent: %s", destination)
	}
	if placed.Text == rendered {
		return nil
	}
	return w.Files.Write(destination, rendered)
}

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
	exe, err := w.tool("rtk")
	if err != nil {
		return err
	}
	result, err := w.Host.Run([]string{exe, "--version"}, w.Environ, "", rtkTimeout)
	if err != nil {
		return err
	}
	version := piagent.RtkVersion(result.Code, result.Stdout)
	if version == "" {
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
	if err := childFailed("rtk init", init.Code, init.Stderr); err != nil {
		return err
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
