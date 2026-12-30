// Package winhost decides what a native Windows host's persisted settings
// mean: the PATH the registry keeps, the PowerShell profile deploy manages,
// and the copies of tools that outrank the managed ones.
//
// A persisted setting outlives this shell, so a PATH that looks right here
// can still leave the next program the operator starts without git, without
// System32, or with a bare `bash` that lands inside a WSL distro. Everything
// in this package takes the strings that were read and returns lines; it
// reads nothing itself.
package winhost

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/hironow/dotfiles/tools/doctor/internal/machine"
	"github.com/hironow/dotfiles/tools/doctor/internal/report"
)

func one(level report.Level, name, detail string, notes ...string) []machine.Finding {
	return []machine.Finding{{
		Line:  report.Line{Level: level, Name: name, Detail: detail},
		Notes: notes,
	}}
}

func machinePathRepair() []string {
	return []string{
		"    powershell -ExecutionPolicy Bypass -File scripts/restore_machine_path.ps1",
		"    powershell -ExecutionPolicy Bypass -File scripts/restore_machine_path.ps1 -Apply",
	}
}

// MachinePath reports the system-wide PATH. Without System32 in it, every
// fresh shell is born with no powershell.exe, where.exe or reg.exe; the
// repair needs an elevated shell and a human's eyes on the machine-specific
// entries, so this only detects and advises.
func MachinePath(path string) []machine.Finding {
	if strings.Contains(strings.ToLower(path), "system32") {
		return one(report.OK, "win-machine-path", "Machine PATH present (reaches System32)")
	}
	return one(report.Warn, "win-machine-path",
		fmt.Sprintf("Machine PATH is empty or missing System32 (len=%d) -- fresh shells have no System32 tools", len(path)),
		append([]string{
			"    Fix (dry-run first; -Apply self-elevates via UAC = ELEVATED write,",
			"    Registry.SetValue + ExpandString so %SystemRoot% stays expandable):",
		}, machinePathRepair()...)...)
}

// Cygpath reports whether the persisted PATH reaches Git's usr\bin, which is
// where cygpath lives. just needs it for every shebang recipe, and a
// PowerShell session sees only the persisted PATH.
func Cygpath(persistedPath []PathEntry, gitRoot string) []machine.Finding {
	const usrBin = `\usr\bin`
	if reaches(persistedPath, gitRoot+usrBin) {
		return one(report.OK, "win-cygpath", "persisted PATH reaches "+gitRoot+usrBin)
	}
	return one(report.Warn, "win-cygpath",
		"just shebang recipes fail from PowerShell (cygpath not on persisted PATH)", appendToUserPath(gitRoot, usrBin)...)
}

// GitCmd reports whether the persisted PATH reaches Git\cmd, where git.exe
// itself lives. usr\bin passing says nothing about git: without Git\cmd every
// fresh non-Git-Bash session has no git at all.
func GitCmd(persistedPath []PathEntry, gitRoot string) []machine.Finding {
	const cmd = `\cmd`
	if reaches(persistedPath, gitRoot+cmd) {
		return one(report.OK, "win-git-cmd", "persisted PATH reaches "+gitRoot+cmd)
	}
	return one(report.Warn, "win-git-cmd",
		`fresh (non-Git-Bash) sessions have no git (Git\cmd not on persisted PATH)`, appendToUserPath(gitRoot, cmd)...)
}

// appendToUserPath is the advice for a folder of Git that no entry reaches.
func appendToUserPath(gitRoot, folder string) []string {
	return []string{
		"    Fix: just harden-env   (or run in PowerShell, then open a new session:)",
		"    [Environment]::SetEnvironmentVariable('Path', ([Environment]::GetEnvironmentVariable('Path','User')" +
			".TrimEnd(';') + ';" + lasting(gitRoot) + folder + "'), 'User')",
	}
}

// lasting names an install of Git so that an update keeps the name: scoop
// removes apps\git\<old version>, and leads apps\git\current to the new one.
func lasting(gitRoot string) string {
	above := gitRoot[:strings.LastIndex(gitRoot, `\`)+1]
	if !strings.HasSuffix(strings.ToLower(above), `\apps\git\`) {
		return gitRoot
	}
	return above + "current"
}

// reaches says whether an entry of a PATH leads to a folder.
func reaches(entries []PathEntry, folder string) bool {
	return slices.ContainsFunc(entries, func(entry PathEntry) bool { return normalize(entry.Resolved) == normalize(folder) })
}

// normalize names a Windows path the way Windows compares it: case does not
// matter, and a trailing separator means nothing.
func normalize(path string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(path)), `\`)
}

// PathEntry is one entry of a PATH, as written and as it resolves.
// A scoop install reaches Git through a `current` junction, so only the
// resolved path tells two entries apart.
type PathEntry struct {
	Raw      string
	Resolved string
}

// BashShadow reports which bash a native process gets. System32 carries the
// WSL launcher, so a bare `bash` -- a GitHub runner's `shell: bash` among
// them -- lands inside a WSL distro unless Git\bin comes first.
func BashShadow(entries []PathEntry, gitBin string) []machine.Finding {
	want := normalize(gitBin)
	if want == "" {
		return one(report.Warn, "win-bash-shadow",
			`Git\bin could not be resolved, so which bash a bare command gets is unverified`)
	}
	// Windows takes the first match, so the first of the two decides.
	for _, entry := range entries {
		if normalize(entry.Resolved) == want {
			return one(report.OK, "win-bash-shadow", `Machine PATH reaches Git\bin before System32 (bare bash = Git Bash)`)
		}
		if strings.HasSuffix(normalize(entry.Raw), `\system32`) {
			break
		}
	}
	return one(report.Warn, "win-bash-shadow",
		"bare bash resolves to System32 (WSL launcher) -- CI shell:bash steps on this box land inside a WSL distro",
		append([]string{`    Fix (dry-run first; -Apply prepends Git\bin ahead of System32):`}, machinePathRepair()...)...)
}

// UvHardening reports the uv configuration native Windows uv actually reads,
// %APPDATA%\uv\uv.toml and not ~/.config/uv. Without it the quarantine is
// off and any `uv run` rewrites a committed uv.lock.
func UvHardening(present bool) []machine.Finding {
	if present {
		return one(report.OK, "win-uv-hardening", "APPDATA uv/uv.toml present (quarantine active)")
	}
	return one(report.Warn, "win-uv-hardening",
		"APPDATA uv/uv.toml missing (uv quarantine off; uv.lock churn) -- run: just harden-env")
}

// UnixClis reports the Unix tools the hooks and the gates shell out to. They
// come from scoop on Windows, and their absence shows up as a cryptic
// `command not found` inside a hook.
func UnixClis(jq, shellcheck bool) []machine.Finding {
	if jq && shellcheck {
		return one(report.OK, "win-clis", "jq + shellcheck present")
	}
	return one(report.Warn, "win-clis", "missing jq and/or shellcheck -- run: scoop install jq shellcheck")
}

// ManagedCLIs are the CLIs mise owns and a WinGet install would shadow.
func ManagedCLIs() []string {
	return []string{"codex", "claude", "copilot", "pi", "rtk", "headroom"}
}

// linked are those of them that WinGet put on PATH. Windows runs claude.exe,
// and that is the name WinGet writes, in capitals or not.
func linked(shims []string) []string {
	return slices.DeleteFunc(ManagedCLIs(), func(name string) bool {
		return !slices.ContainsFunc(shims, func(shim string) bool {
			return strings.EqualFold(shim, name) || strings.EqualFold(shim, name+".exe")
		})
	})
}

// managed are those that mise really holds: `mise which` found them.
func managed(which map[string]machine.Answer) []string {
	return slices.DeleteFunc(ManagedCLIs(), func(name string) bool { return !which[name].Worked() })
}

// WinGetShadow reports WinGet copies of the CLIs mise manages. A WinGet shim
// lives in WinGet/Links, which outranks mise on PATH. A WinGet copy of
// something mise does not manage is just an install, not a shadow.
func WinGetShadow(links, miseManaged []string) []machine.Finding {
	managed := make(map[string]bool, len(miseManaged))
	for _, name := range miseManaged {
		managed[name] = true
	}
	var shadows []string
	for _, name := range links {
		if managed[name] {
			shadows = append(shadows, name)
		}
	}
	if len(shadows) == 0 {
		return one(report.OK, "winget-shadow", "no WinGet copies shadowing mise-managed CLIs")
	}
	return one(report.Warn, "winget-shadow",
		"WinGet copies shadow mise on PATH: "+strings.Join(shadows, " ")+" -- run: winget uninstall --id <package>")
}

// ProfileState is what was read about this host's deployed state: the four
// managed blocks of the PowerShell profile pwsh really loads, their order,
// and the global mise config.
type ProfileState struct {
	HasStarshipBlock bool
	HasMiseBlock     bool
	HasCorepackBlock bool
	// StarshipBeforeMise is true when the starship block sits ahead of the
	// mise one, where it silently skips.
	StarshipBeforeMise bool
	// MiseBlockOutdated is true for a block written before ADR-0086, which
	// activates mise inside GitHub Actions jobs too.
	MiseBlockOutdated bool
	HasJevBlock       bool
	// JevBlockOutdated is true for a block that calls a launcher this checkout
	// no longer has: j-cc and j-pi fail in every new PowerShell.
	JevBlockOutdated bool
}

// ProfileAnswer is what the facts of the PowerShell profile add up to.
type ProfileAnswer struct {
	Profile         string
	Legacy          string
	State           ProfileState
	MiseUnclosed    bool
	JevUnclosed     bool
	LegacyHasBlocks bool
}

// profileKeys are the facts a complete answer carries. A missing one means
// the reader stopped early, not that the block is gone.
func profileKeys() []string {
	return []string{
		"profile", "legacy",
		"block-init", "block-activate", "block-corepack",
		"starship-before-mise", "mise-block", "jev-block", "legacy-blocks",
	}
}

func keysAndValues(text string) map[string]string {
	facts := map[string]string{}
	for _, line := range machine.Lines(text) {
		if key, value, found := strings.Cut(line, "="); found {
			facts[key] = value
		}
	}
	return facts
}

// Profile reports the state of the PowerShell profile deploy manages.
// scripts/ps_profile_facts.sh does the reading, because the text of the
// managed blocks belongs to the side that writes them, and doctor must not
// keep a second copy of it.
func Profile(script machine.Answer) []machine.Finding {
	answer, unreadable := ProfileFacts(script.ExitCode, keysAndValues(script.Stdout))
	if len(unreadable) > 0 {
		return unreadable
	}
	return slices.Concat(
		Deployed(answer.State),
		ProfileUnclosed(answer),
		ProfileLegacy(answer.Profile, answer.Legacy, answer.LegacyHasBlocks),
	)
}

// ProfileFacts turns what scripts/ps_profile_facts.sh said into the answer the
// profile lines are decided from. An answer that did not arrive, or arrived
// without one of its facts, yields a WARN of its own and no answer: doctor
// never reports a block as missing when it could not look (ADR-0066).
func ProfileFacts(exitCode int, facts map[string]string) (ProfileAnswer, []machine.Finding) {
	if exitCode != 0 {
		return ProfileAnswer{}, one(report.Warn, "win-profile-facts",
			"scripts/ps_profile_facts.sh exited "+strconv.Itoa(exitCode)+
				"; the PowerShell profile was not read -- run: bash scripts/ps_profile_facts.sh")
	}
	if problem := facts["marker-error"]; problem != "" {
		return ProfileAnswer{}, one(report.Warn, "win-profile-marker", problem)
	}
	var missing []string
	for _, key := range profileKeys() {
		if _, found := facts[key]; !found {
			missing = append(missing, key)
		}
	}
	if len(missing) > 0 {
		return ProfileAnswer{}, one(report.Warn, "win-profile-facts",
			"scripts/ps_profile_facts.sh answered without "+strings.Join(missing, " ")+
				"; the PowerShell profile was not read -- run: bash scripts/ps_profile_facts.sh")
	}
	miseState, jevState := facts["mise-block"], facts["jev-block"]
	return ProfileAnswer{
		Profile: facts["profile"],
		Legacy:  facts["legacy"],
		State: ProfileState{
			HasStarshipBlock:   facts["block-init"] == "yes",
			HasMiseBlock:       facts["block-activate"] == "yes",
			HasCorepackBlock:   facts["block-corepack"] == "yes",
			StarshipBeforeMise: facts["starship-before-mise"] == "yes",
			MiseBlockOutdated:  miseState == "stale",
			HasJevBlock:        jevState != "absent",
			JevBlockOutdated:   jevState == "stale",
		},
		MiseUnclosed:    miseState == "unclosed",
		JevUnclosed:     jevState == "unclosed",
		LegacyHasBlocks: facts["legacy-blocks"] == "yes",
	}, nil
}

// Deployed reports the state of the managed blocks as one line. What `just
// deploy` places besides them, the mise config, is the check mise-config.
func Deployed(state ProfileState) []machine.Finding {
	var stale []string
	for _, block := range []struct {
		present bool
		name    string
	}{
		{state.HasStarshipBlock, "profile:init"},
		{state.HasMiseBlock, "profile:activate"},
		{state.HasCorepackBlock, "profile:corepack"},
		{state.HasJevBlock, "profile:jev"},
	} {
		if !block.present {
			stale = append(stale, block.name)
		}
	}
	if state.StarshipBeforeMise {
		stale = append(stale, "profile:starship-before-mise")
	}
	if state.MiseBlockOutdated {
		stale = append(stale, "profile:mise-activate-outdated")
	}
	if state.JevBlockOutdated {
		stale = append(stale, "profile:jev-outdated")
	}
	if len(stale) == 0 {
		return one(report.OK, "win-deploy", "PowerShell profile blocks in sync")
	}
	return one(report.Warn, "win-deploy", "stale/missing: "+strings.Join(stale, ", ")+" -- run: just deploy")
}

// ProfileUnclosed reports the managed blocks with no end marker. deploy never
// rewrites one, because it may hold the operator's own settings, so doctor
// asks for a hand. A healthy profile gets no line.
func ProfileUnclosed(answer ProfileAnswer) []machine.Finding {
	var findings []machine.Finding
	for _, block := range []struct {
		unclosed   bool
		line, name string
	}{
		{answer.MiseUnclosed, "win-profile-mise-unclosed", "mise activate"},
		{answer.JevUnclosed, "win-profile-jev-unclosed", "Jev launchers"},
	} {
		if block.unclosed {
			findings = append(findings, one(report.Warn, block.line,
				"the "+block.name+" block in "+answer.Profile+
					" has no end marker -- close or remove it, then run: just deploy")...)
		}
	}
	return findings
}

// ProfileLegacy reports managed blocks left in the profile pwsh does not
// load. A deploy from before the profile path was resolved wrote them to the
// Documents path, which OneDrive redirects away; whoever reads that file is
// misled by them.
func ProfileLegacy(loaded, legacy string, legacyHasBlocks bool) []machine.Finding {
	if legacy == loaded || !legacyHasBlocks {
		return nil
	}
	return one(report.Warn, "win-profile-legacy",
		"managed blocks in "+legacy+" (pwsh loads "+loaded+") -- run: just clean && just deploy")
}

// gitSubdirectories are the directories Git for Windows keeps its own git.exe
// in. A shim elsewhere (scoop's shims, for one) tells nothing about the
// install, so it yields no root.
// The deeper ones come first: `mingw64\bin` also ends in `bin`. Git 2.56
// moved from `mingw64` to `ucrt64`.
func gitSubdirectories() []string {
	return []string{`ucrt64\bin`, `mingw64\bin`, `mingw32\bin`, `usr\bin`, `cmd`, `bin`}
}

// gitExecDirectories are the directories it keeps its internal programs in.
func gitExecDirectories() []string {
	return []string{`ucrt64\libexec\git-core`, `mingw64\libexec\git-core`, `mingw32\libexec\git-core`}
}

// GitRootFrom returns the root of the Git for Windows install that owns the
// given git.exe, or an empty string when the path says nothing about one.
// Everything doctor needs on Windows -- usr\bin for cygpath, cmd for git
// itself, bin for the bash a bare command resolves to -- hangs off that root.
func GitRootFrom(exe string) string {
	parts := strings.Split(strings.TrimSpace(exe), `\`)
	return rootAbove(parts[:len(parts)-1], gitSubdirectories())
}

// GitRootFromExecPath returns the same root from what `git --exec-path` says.
// The git behind a shim answers with its own directory, so this finds an
// install that the path of the shim does not name.
func GitRootFromExecPath(execPath string) string {
	dir := strings.ReplaceAll(strings.TrimSpace(execPath), "/", `\`)
	return rootAbove(strings.Split(dir, `\`), gitExecDirectories())
}

// rootAbove takes the first of the known subdirectories off the end of a
// directory, and returns what is left, or an empty string without a match.
func rootAbove(dir, subdirectories []string) string {
	for _, subdirectory := range subdirectories {
		depth := strings.Count(subdirectory, `\`) + 1
		if len(dir) < depth {
			continue
		}
		if strings.EqualFold(strings.Join(dir[len(dir)-depth:], `\`), subdirectory) {
			return strings.Join(dir[:len(dir)-depth], `\`)
		}
	}
	return ""
}

// SplitPath reads a persisted PATH into its entries, dropping the empty ones
// a trailing or doubled separator leaves behind.
func SplitPath(path string) []string {
	var entries []string
	for _, entry := range strings.Split(path, ";") {
		if trimmed := strings.TrimSpace(entry); trimmed != "" {
			entries = append(entries, trimmed)
		}
	}
	return entries
}

// GitInstall reports the Git for Windows install the other Windows checks
// hang off: cygpath lives in its usr\bin, git.exe in its cmd, and the bash a
// bare command resolves to in its bin. A resolved install gets no line of its
// own; an unresolved one must not leave those three checks silent, and it must
// not say that a git which is on PATH is missing.
func GitInstall(exe, root string) []machine.Finding {
	const unverified = "so cygpath, git and the bash a bare command resolves to are unverified"
	switch {
	case root != "":
		return nil
	case exe == "":
		return one(report.Warn, "win-git-install", "git is not on PATH, "+unverified)
	default:
		return one(report.Warn, "win-git-install",
			exe+" belongs to no Git for Windows install doctor knows, "+unverified)
	}
}
