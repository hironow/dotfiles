package rules

import (
	"strings"
	"testing"
)

const installerFixture = `RUN apt-get install podman netavark aardvark-dns uidmap fuse-overlayfs
USER testuser
exec /usr/bin/podman "$@"
podman-provisioning-calls
ARG DOTFILES_INSTALL_ACCEPTANCE_RUN
RUN test -n "$DOTFILES_INSTALL_ACCEPTANCE_RUN" && bash /tmp/dotfiles-repo/install.sh
printf 'DOTFILES_INSTALL_PASS1:%s\n' "$DOTFILES_INSTALL_ACCEPTANCE_RUN"
RUN bash /tmp/dotfiles-repo/install.sh
printf 'DOTFILES_INSTALL_PASS2:%s\n' "$DOTFILES_INSTALL_ACCEPTANCE_RUN"
test "$(wc -l
test "$(sort -u
printf 'DOTFILES_INSTALL_TRIPWIRE:%s\n' "$DOTFILES_INSTALL_ACCEPTANCE_RUN"
`

func TestInstallerAcceptanceFacts(t *testing.T) {
	p := installerDockerfile
	runAcceptanceCases(t, installerAcceptanceFacts(), func() Inputs { return Inputs{p: installerFixture} }, []ruleCase{
		{"sudo grant", edit(p, "USER testuser", "RUN echo NOPASSWD\nUSER testuser"), "test_installer_image_provisions_native_podman_before_nonroot_setup"},
		{"late package", edit(p, "uidmap fuse-overlayfs\nUSER testuser", "uidmap\nUSER testuser\nfuse-overlayfs"), "test_installer_image_provisions_native_podman_before_nonroot_setup"},
		{"one install", edit(p, "RUN bash /tmp/dotfiles-repo/install.sh", "RUN true"), "test_installer_image_provisions_native_podman_before_nonroot_setup"},
		{"early nonce", edit(p, "USER testuser", "ARG DOTFILES_INSTALL_ACCEPTANCE_RUN\nUSER testuser"), "test_installer_image_busts_only_setup_cache_and_emits_run_bound_evidence"},
		{"no nonce check", edit(p, `test -n "$DOTFILES_INSTALL_ACCEPTANCE_RUN"`, "true"), "test_installer_image_busts_only_setup_cache_and_emits_run_bound_evidence"},
		{"late count", edit(p, `test "$(wc -l`, "true"), "test_installer_image_busts_only_setup_cache_and_emits_run_bound_evidence"},
		{"no second marker", edit(p, "DOTFILES_INSTALL_PASS2:%s", "PASS2"), "test_installer_image_busts_only_setup_cache_and_emits_run_bound_evidence"},
		{"CRLF", edit(p, "\n", "\r\n"), ""},
	})
}

const psProfileFixture = `ps_profile_lib.sh
resolve_ps_profile
ps_profile_legacy
legacy-blocks
deploy_ps_profile() {
# >>> dotfiles managed block: Jev launchers >>>
}
# >>> dotfiles managed block: login PATH >>>
remove_managed_blocks "$file" "its name" --profile 'starship init' 'Jev launchers'
remove_managed_blocks "$other" "its label" 'login PATH'
`

func TestPSProfileFacts(t *testing.T) {
	base := func() Inputs {
		return Inputs{
			deployScriptPath: psProfileFixture, cleanScriptPath: psProfileFixture, psProfileFactsScript: psProfileFixture,
			psProfileLibPath:            "# >>> dotfiles managed block: starship init >>>\n# >>> dotfiles managed block: $2 >>>\n",
			"scripts/managed_block.awk": "    else if (block ~ /^(starship init|Jev launchers)$/)\n",
		}
	}
	cases := []ruleCase{
		{"no legacy sweep", edit(cleanScriptPath, "ps_profile_legacy", ""), "test_clean_also_sweeps_legacy_profile"},
		{"no legacy warning", edit(psProfileFactsScript, "legacy-blocks", ""), "the profile reader finds the legacy profile too"},
		{"missing Jev removal", edit(cleanScriptPath, " 'Jev launchers'", ""), "test_clean_removes_every_block_deploy_writes"},
		{"label only", edit(cleanScriptPath, `"its name" --profile 'starship init' 'Jev launchers'`, `'Jev launchers'`), "test_clean_removes_every_block_deploy_writes"},
		{"label matches a block", edit(cleanScriptPath, `"its name" --profile 'starship init' 'Jev launchers'`, `'Jev launchers' --profile 'starship init'`), "test_clean_removes_every_block_deploy_writes"},
		{"wrong file", func(in Inputs) {
			edit(cleanScriptPath, " 'Jev launchers'", "")(in)
			edit(cleanScriptPath, "'login PATH'", "'login PATH' 'Jev launchers'")(in)
		}, "test_clean_removes_every_block_deploy_writes"},
		{"wrong profile", edit(cleanScriptPath, `"its label" 'login PATH'`, `"its label" --profile 'login PATH'`), "test_clean_removes_every_block_deploy_writes"},
		{"name in comment", edit(cleanScriptPath, " 'Jev launchers'", " # 'Jev launchers'"), "test_clean_removes_every_block_deploy_writes"},
		{"label with spaces", edit(cleanScriptPath, `"its name"`, `"a long name"`), ""},
		{"comment after a call", edit(cleanScriptPath, "'Jev launchers'", "'Jev launchers' # don't count this"), ""},
		{"empty written set", func(in Inputs) {
			in[deployScriptPath] = strings.ReplaceAll(psProfileFixture, "# >>> dotfiles managed block:", "# other:")
		}, "test_clean_removes_every_block_deploy_writes"},
		{"no profile marker", edit(deployScriptPath, "# >>> dotfiles managed block:", "# other:"), "managed_block.awk"},
		{"only library markers match the list", func(in Inputs) {
			edit(deployScriptPath, "# >>> dotfiles managed block: Jev launchers >>>", "")(in)
			edit(managedBlockScript, "|Jev launchers", "")(in)
		}, "no profile markers"},
		{"only deploy markers match the list", func(in Inputs) {
			edit(psProfileLibPath, "# >>> dotfiles managed block: starship init >>>", "")(in)
			edit(managedBlockScript, "starship init|", "")(in)
		}, "no profile markers"},
		{"missing in library cleanup", edit(cleanScriptPath, "'starship init' ", ""), "test_clean_removes_every_block_deploy_writes"},
		{"awk misses a profile block", edit("scripts/managed_block.awk", "|Jev launchers", ""), "managed_block.awk"},
		{"awk misses a library block", edit("scripts/managed_block.awk", "starship init|", ""), "managed_block.awk"},
		{"awk counts a non-profile block", edit("scripts/managed_block.awk", "Jev launchers", "Jev launchers|login PATH"), "managed_block.awk"},
		{"commented list", edit("scripts/managed_block.awk", "else if", "# else if"), "managed_block.awk"},
		{"untrimmed capture", edit(cleanScriptPath, "'Jev launchers'", "'Jev launchers '"), "test_clean_removes_every_block_deploy_writes"},
		{"Unicode strip and splitlines", edit(cleanScriptPath, "remove_managed_blocks", "\u0085\u2003remove_managed_blocks"), ""},
		{"removed by hand", edit(cleanScriptPath, "remove_managed_blocks", "sed -i"), "test_clean_removes_every_block_deploy_writes"},
	}
	for _, p := range []string{deployScriptPath, cleanScriptPath, psProfileFactsScript} {
		cases = append(cases,
			ruleCase{p + " unresolved", edit(p, "resolve_ps_profile", ""), "test_scripts_resolve_profile_instead_of_hardcoding"},
			ruleCase{p + " hardcoded", edit(p, "ps_profile_lib.sh", `ps_profile="$HOME/Documents/PowerShell`), "test_scripts_resolve_profile_instead_of_hardcoding"})
	}
	runAcceptanceCases(t, psProfileFacts(), base, cases)
}

func TestZshStartupFacts(t *testing.T) {
	base := func() Inputs {
		return Inputs{zshrcPath: "# DOCKER_HOST= is only a comment\nexport PODMAN_COMPOSE_PROVIDER=podman-compose\nzle -N _ctrl_enter_newline\nbindkey '^[[13;5u' _ctrl_enter_newline\n"}
	}
	runAcceptanceCases(t, zshStartupFacts(), base, []ruleCase{
		{"engine probe", edit(zshrcPath, "export PODMAN", "podman machine inspect\nexport PODMAN"), "test_shell_selects_the_provider_without_probing_or_redirecting_engines"},
		{"no provider", edit(zshrcPath, "=podman-compose", "=other"), "test_shell_selects_the_provider_without_probing_or_redirecting_engines"},
		{"first occurrence wins", edit(zshrcPath, "# DOCKER_HOST= is only a comment", "# bindkey '^[[13;5u'"), "test_the_widget_exists_before_it_is_bound"},
		{"no registration", edit(zshrcPath, "zle -N", "zle -X"), "test_the_widget_exists_before_it_is_bound"},
		{"Unicode comment and CR", edit(zshrcPath, "# DOCKER_HOST= is only a comment\n", "\u2003# DOCKER_HOST=\r"), ""},
	})
}

const tmuxKeyFixture = "# xterm-keys extended-keys-format\nset -s extended-keys always\nset -as terminal-features 'xterm*:extkeys'\n"

func TestTmuxKeyFacts(t *testing.T) {
	p := tmuxConfPath
	runAcceptanceCases(t, tmuxKeyFacts(), func() Inputs { return Inputs{p: tmuxKeyFixture} }, []ruleCase{
		{"not forced", edit(p, "always", "on"), "test_tmux_forces_extended_keys_for_clients_that_never_asked"},
		{"duplicate command", edit(p, "set -s extended-keys always", "set -s extended-keys always\nset -s extended-keys always"), "test_tmux_forces_extended_keys_for_clients_that_never_asked"},
		{"redundant option", edit(p, "# xterm-keys", "set -w xterm-keys"), "test_tmux_does_not_add_xterm_keys_or_switch_the_format"},
		{"format", edit(p, "# xterm-keys", "set -s extended-keys-format"), "test_tmux_does_not_add_xterm_keys_or_switch_the_format"},
		{"Unicode lines and whitespace", edit(p, "\nset -s", "\u0085\u001cset -s"), ""},
	})
}

func runAcceptanceCases(t *testing.T, rule Rule, base func() Inputs, cases []ruleCase) {
	t.Helper()
	for _, c := range cases {
		if c.expect != "" {
			runCases(t, rule, base, []ruleCase{c})
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			in := base()
			c.change(in)
			if got := rule.Check(in); len(got) != 0 {
				t.Fatalf("accepted input: %v", got)
			}
		})
	}
}

func TestInstallerEvidenceNamesACallMissingOnlyWhenItIsAbsent(t *testing.T) {
	p := installerDockerfile
	joined := func(text string) string {
		return strings.Join(installerEvidence(map[string]string{p: text}), "\n")
	}
	atStart := strings.Join([]string{
		installerCall,
		"USER testuser",
		"ARG " + acceptanceNonce,
		installerCall,
		"DOTFILES_INSTALL_PASS1:%s",
		"DOTFILES_INSTALL_PASS2:%s",
		"DOTFILES_INSTALL_TRIPWIRE:%s",
		"",
	}, "\n")
	if got := joined(atStart); strings.Contains(got, "first installer call is missing") {
		t.Fatalf("a call at the start of the file was reported missing: %s", got)
	}
	anchored := `test "$(wc -l` + "\n" + atStart
	if got := joined(anchored); strings.Contains(got, `tripwire must follow test "$(wc -l`) {
		t.Fatalf("an anchor at the start of the file was reported late: %s", got)
	}
	if got := joined("USER testuser\n"); !strings.Contains(got, "first installer call is missing") {
		t.Fatalf("an absent call was not named: %s", got)
	}
}
