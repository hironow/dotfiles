package rules

import (
	"fmt"
	"regexp"
	"strings"
)

// The runner GC scripts (ADR-0035, ADR-0067) and the tests that read them.
const (
	gcWin        = "scripts/runner_gc_win.ps1"
	gcInstallSh  = "scripts/install_runner_gc.sh"
	gcInstallWin = "scripts/install_runner_gc_win.ps1"
	compactSh    = "scripts/wsl_compact.sh"
	vhdxLib      = "scripts/wsl_vhdx_lib.sh"
	fsckSh       = "scripts/wsl_fsck.sh"
)

// runnerGcFacts: the runner GC, compaction and status scripts keep
// what the tests that read them held. Findings name the removed test of
// tests/unit/test_runner_gc.py and its neighbours.
func runnerGcFacts() Rule {
	// Some removed tests put \b after [^#]*, as in ^\s*[^#]*\bsed. Go has no
	// lookbehind, so the facts hold the same pattern with the \b moved into the
	// last character [^#]* takes: (?:[^#]*[^#\w])?sed. The word after it starts
	// with a word character, so Python's \b there means "nothing, or a non-word
	// character, before it", which is what the rewrite reads.
	runnerGcFactList := []scriptFact{
		fact("test_dispatchers_disable_msys_path_conversion", dispatchersDisableMsys),
		// The launcher at the old path only starts the Go sweep: the runner's
		// .env and the hourly task of installed machines point at it.
		fact("the launcher starts the sweep of Go and nothing else",
			has(gcWin, "output\\disk-gc\\disk-gc.exe", "& $exe runner --job-end"),
			lacks(gcWin, "Remove-Item", "podman")),
		// A hook that fails fails the job, whatever the sweep did.
		fact("the launcher never fails the job",
			matches(gcWin, `(?m)^exit 0$`)),
		fact("test_installer_upserts_hook_without_duplicating",
			matches(gcInstallSh, `grep -v "\^\$\{_key\}="`, `(?m)^\s*_upsert_env "\$_env" "\$_hook_key" "\$_dest"$`),
			noLine(gcInstallSh, `^\s*(?:[^#]*[^#\w])?sed\s+-i\b`)),
		// Without it nobody makes /run/user/<uid> after a restart of the distro,
		// and the sweep of the rootless Podman stops without a word (#870).
		fact("the installer lets the user of a runner linger",
			matches(gcInstallSh, `(?m)^\s*_linger "\$_dir" \|\| _failed=1$`)),
		fact("test_compaction_stays_advisory",
			has(compactSh, "--shutdown"),
			noMatch(compactSh, `(?m)^\s*[^#]*wsl\.exe --shutdown`, `(?m)^\s*[^#]*--allow-unsafe`, `(?m)^\s*[^#]*--set-sparse\s+(true|1)\b`)),
		fact("test_windows_installer_upserts_hook_without_bom",
			has(gcInstallWin, "UTF8Encoding($false)", `-notmatch "^$hookKey="`, "Unregister-ScheduledTask")),
		fact("test_windows_entrypoint_drives_both_runners",
			has(gcInstallSh, "wsl.exe", "install_runner_gc_win.ps1"),
			lacks(gcInstallSh, "exec wsl.exe")),
		fact("test_compaction_measures_allocated_not_logical_size", has(compactSh, "du -B1")),
		fact("test_compaction_resolves_vhdx_for_the_target_distro",
			lacks(compactSh, "head -1"),
			lacks(vhdxLib, "head -1"),
			has(vhdxLib, "Lxss", "DistributionName"),
			has(compactSh, "wsl_vhdx_path")),
		fact("test_hook_payload_carries_a_script_extension",
			matches(gcInstallSh, `_dest="/usr/local/bin/runner-gc\.sh"`)),
		fact("test_windows_hook_is_a_path_not_a_command_line",
			matches(gcInstallWin, `(?m)^\s*\$hookCmd\s*=\s*\$payload\s*(-replace\s+'\\\\',\s*'/')?\s*$`)),
		fact("test_windows_installer_survives_without_elevation",
			has(gcInstallWin, "S4U"),
			matches(gcInstallWin, `catch\s*\{`)),
		fact("test_no_ambiguous_and_or_chains", noAndOrChains),
		fact("test_gc_installer_offers_uac_elevation_for_s4u",
			has(gcInstallWin, "-Verb RunAs", "'-Retention'", "'-Distro'", "Start-Transcript", "only while signed in")),
		fact("test_windows_hook_path_is_dotenv_parseable",
			matches(gcInstallWin, `-replace\s+'\\\\'\s*,\s*'/'`)),
		fact("test_fsck_shares_the_locate_hint",
			lacks(fsckSh, "--get-location"),
			has(fsckSh, "wsl_vhdx_locate_hint")),
	}
	return factRule(
		"runner-gc-facts",
		"the runner GC scripts keep their guards: job detection, no unfiltered prune, advisory compaction, the hook's shape, the workspace sweep's proofs",
		[]string{gcWin, gcInstallSh, gcInstallWin, compactSh, vhdxLib, fsckSh},
		runnerGcFactList,
	)
}

// dispatchersDisableMsys: Git Bash rewrites unix-looking argv before wsl.exe
// receives it, so every dispatcher that calls wsl.exe disables it.
func dispatchersDisableMsys(files map[string]string) []string {
	var out []string
	for _, path := range []string{gcInstallSh, compactSh} {
		text := files[path]
		if strings.Contains(text, "wsl.exe") && (!strings.Contains(text, "MSYS_NO_PATHCONV=1") || !strings.Contains(text, "MSYS2_ARG_CONV_EXCL")) {
			out = append(out, path+" calls wsl.exe without MSYS_NO_PATHCONV=1 and MSYS2_ARG_CONV_EXCL")
		}
	}
	return out
}

// noAndOrChains: `A && B || C` runs C when B fails.
func noAndOrChains(files map[string]string) []string {
	chain := regexp.MustCompile(`&&.*\|\|`)
	var out []string
	for _, path := range []string{gcInstallSh, compactSh} {
		for line := range strings.SplitSeq(files[path], "\n") {
			stripped := strings.TrimSpace(line)
			if !strings.HasPrefix(stripped, "#") && chain.MatchString(stripped) {
				out = append(out, fmt.Sprintf("%s: spell as if/else: %s", path, stripped))
			}
		}
	}
	return out
}
