package rules

import "testing"

const gcWinFixture = `param([string]$Retention)
$exe = Join-Path (Split-Path -Parent $PSScriptRoot) 'output\disk-gc\disk-gc.exe'
if (-not (Test-Path -LiteralPath $exe)) { Write-Host 'not built'; exit 0 }
if ($Retention) { $env:RUNNER_GC_RETENTION = $Retention }
& $exe runner --job-end
exit 0
`

const installShFixture = `_dest="/usr/local/bin/runner-gc.sh"
grep -v "^${_key}=" "$_file" > tmp
_upsert_env "$_env" "$_hook_key" "$_dest"
MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*' wsl.exe -d x -- bash /x
powershell.exe -File install_runner_gc_win.ps1
`

const installWinFixture = `$enc = New-Object System.Text.UTF8Encoding($false)
$lines = $lines | Where-Object { $_ -notmatch "^$hookKey=" }
Unregister-ScheduledTask -TaskName x -Confirm:$false
$hookCmd = $payload -replace '\\', '/'
$principal = 'S4U'
try { Register-ScheduledTask x } catch { Write-Output 'fires only while signed in' }
Start-Process powershell.exe -Verb RunAs -ArgumentList @('-Retention', $Retention, '-Distro', $Distro)
Start-Transcript -Path x
`

const statusShFixture = `[ -n "$hook" ] || { echo "hook: not set in $env"; continue; }
grep -lF "${_h} is not a valid path to a script" x
Select-String -SimpleMatch -Pattern ($h + ' is not a valid path to a script')
bash "$dir/gc_github_status.sh"
echo "just runner-svc-restart -Force"
printf 'systemctl restart actions.runner.%s.%s.service'
`

func gcBase() Inputs {
	return Inputs{
		gcWin:          gcWinFixture,
		gcInstallSh:    installShFixture,
		gcInstallWin:   installWinFixture,
		compactSh:      "# never runs wsl --shutdown itself\necho 'run: wsl --shutdown'\ndu -B1 \"$vhdx\"\nvhdx=\"$(wsl_vhdx_path \"$distro\")\"\n",
		vhdxLib:        "reg.exe query 'HKCU\\...\\Lxss' /s | grep DistributionName\n",
		fsckSh:         "wsl_vhdx_locate_hint \"$distro\"\n",
		gcStatusScript: statusShFixture,
		githubStatusSh: "gh api \"orgs/$o/actions/runners\" --paginate --jq '.runners[]'\ngh api \"repos/$r/actions/runners\" --paginate --jq '.runners[]'\necho 'wait 5 min for the self-heal'\n",
	}
}

func TestRunnerGcFacts(t *testing.T) {
	w, is, iw := gcWin, gcInstallSh, gcInstallWin
	runCases(t, runnerGcFacts(), gcBase, []ruleCase{
		{"wsl.exe without MSYS guards", edit(is, "MSYS_NO_PATHCONV=1 MSYS2_ARG_CONV_EXCL='*' wsl.exe", "wsl.exe"), "test_dispatchers_disable_msys_path_conversion"},
		{"the launcher deletes by itself", edit(w, "& $exe runner --job-end", "Remove-Item -Recurse -Force $work"), "the launcher starts the sweep of Go and nothing else"},
		{"the launcher sweeps without --job-end", edit(w, "& $exe runner --job-end", "& $exe runner"), "the launcher starts the sweep of Go and nothing else"},
		{"the launcher hands its exit code to the job", edit(w, "\n& $exe runner --job-end\nexit 0\n", "\n& $exe runner --job-end\n"), "the launcher never fails the job"},
		{"the old line is not stripped", edit(is, `grep -v "^${_key}=" "$_file" > tmp`, `cat "$_file" > tmp`), "test_installer_upserts_hook_without_duplicating"},
		{"the hook skips the upsert", edit(is, `_upsert_env "$_env" "$_hook_key" "$_dest"`, `echo "$_hook_key=$_dest" >>"$_env"`), "test_installer_upserts_hook_without_duplicating"},
		{"sed -i", edit(is, "_dest=", "sed -i 's/x/y/' .env\n_dest="), "test_installer_upserts_hook_without_duplicating"},
		{"compaction stops WSL", edit(compactSh, "du -B1", "wsl.exe --shutdown\ndu -B1"), "test_compaction_stays_advisory"},
		{"compaction forces sparse", edit(compactSh, "du -B1", "wsl --manage x --set-sparse true\ndu -B1"), "test_compaction_stays_advisory"},
		{"compaction allows unsafe", edit(compactSh, "du -B1", "wsl --manage x --allow-unsafe\ndu -B1"), "test_compaction_stays_advisory"},
		{"compaction stops documenting the shutdown", edit(compactSh, "# never runs wsl --shutdown itself\necho 'run: wsl --shutdown'\n", ""), "test_compaction_stays_advisory"},
		{"the .env gets a BOM", edit(iw, "UTF8Encoding($false)", "UTF8Encoding($true)"), "test_windows_installer_upserts_hook_without_bom"},
		{"the Windows hook line is not stripped", edit(iw, `-notmatch "^$hookKey="`, `-notmatch "x"`), "test_windows_installer_upserts_hook_without_bom"},
		{"the old task stays", edit(iw, "Unregister-ScheduledTask -TaskName x -Confirm:$false\n", ""), "test_windows_installer_upserts_hook_without_bom"},
		{"the installer execs into WSL", edit(is, "MSYS2_ARG_CONV_EXCL='*' wsl.exe -d x", "MSYS2_ARG_CONV_EXCL='*' exec wsl.exe -d x"), "test_windows_entrypoint_drives_both_runners"},
		{"the installer skips the Windows leg", edit(is, "powershell.exe -File install_runner_gc_win.ps1\n", ""), "test_windows_entrypoint_drives_both_runners"},
		{"compaction measures the logical size", edit(compactSh, `du -B1 "$vhdx"`, `stat -c %s "$vhdx"`), "test_compaction_measures_allocated_not_logical_size"},
		{"compaction takes the first vhdx", edit(compactSh, "du -B1", "find / -name ext4.vhdx | head -1\ndu -B1"), "test_compaction_resolves_vhdx_for_the_target_distro"},
		{"the resolver ignores the distro", edit(vhdxLib, "grep DistributionName", "grep BasePath"), "test_compaction_resolves_vhdx_for_the_target_distro"},
		{"the payload has no extension", edit(is, `_dest="/usr/local/bin/runner-gc.sh"`, `_dest="/usr/local/bin/runner-gc"`), "test_hook_payload_carries_a_script_extension"},
		{"the Windows hook is a command line", edit(iw, "$hookCmd = $payload -replace '\\\\', '/'", "$hookCmd = \"powershell.exe -File $payload\""), "test_windows_hook_is_a_path_not_a_command_line"},
		{"an unset hook falls through", edit(gcStatusScript, `echo "hook: not set in $env"; continue;`, `echo "hook: not set in $env";`), "test_status_never_claims_proof_for_a_hook_that_is_not_set"},
		{"no S4U fallback", edit(iw, "try { Register-ScheduledTask x } catch { Write-Output 'fires only while signed in' }", "Register-ScheduledTask x; 'fires only while signed in'"), "test_windows_installer_survives_without_elevation"},
		{"an and-or chain", edit(gcStatusScript, `bash "$dir/gc_github_status.sh"`, `[ -n "$x" ] && echo a || echo b`+"\n"+`bash "$dir/gc_github_status.sh"`), "test_no_ambiguous_and_or_chains"},
		{"no UAC relaunch", edit(iw, "-Verb RunAs ", ""), "test_gc_installer_offers_uac_elevation_for_s4u"},
		{"the hook path keeps backslashes", edit(iw, "$hookCmd = $payload -replace '\\\\', '/'", "$hookCmd = $payload"), "test_windows_hook_path_is_dotenv_parseable"},
		{"a phrase search without the hook", edit(gcStatusScript, `grep -lF "${_h} is not a valid path to a script" x`, `grep -lF "is not a valid path to a script" x`), "test_rejection_scan_is_anchored_to_the_hook_path"},
		{"a regex phrase search", edit(gcStatusScript, `grep -lF "${_h} is`, `grep -l "${_h} is`), "test_rejection_scan_matches_literally"},
		{"fsck uses --get-location", edit(fsckSh, "wsl_vhdx_locate_hint", "wsl.exe --get-location"), "test_fsck_shares_the_locate_hint"},
		{"status skips the GitHub section", edit(gcStatusScript, `bash "$dir/gc_github_status.sh"`, ":"), "test_status_feeds_the_github_section"},
		{"a leading-slash endpoint", edit(githubStatusSh, `gh api "orgs/`, `gh api "/orgs/`), "test_github_section_builds_slashless_endpoints_for_both_scopes"},
		{"no -Force hint", edit(gcStatusScript, "just runner-svc-restart -Force", "just runner-svc-restart"), "test_zombie_runbook_survives_its_own_advice"},
		// Python's \s holds NBSP, and é is a word character (CPython 3.14.5).
		{"sed -i after NBSP", edit(is, "_dest=", "sed\u00a0-i 's/x/y/' .env\n_dest="), "test_installer_upserts_hook_without_duplicating"},
	})
}

// What the removed Python tests accepted, the facts accept: a word glued to
// é has no \b before it, and NBSP is \s (CPython 3.14.5).
func TestRunnerGcFactsAcceptWhatPythonAccepted(t *testing.T) {
	is := gcInstallSh
	for name, change := range map[string]func(Inputs){
		"sed -i glued to é": edit(is, "_dest=", "ésed -i 's/x/y/' .env\n_dest="),
	} {
		t.Run(name, func(t *testing.T) { accepts(t, runnerGcFacts(), gcBase, change) })
	}
}
