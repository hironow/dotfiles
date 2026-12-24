package rules

import ()

// autostartPs1 is the logon payload that boots the runner's WSL distro and
// stays attached as its keepalive client.
const autostartPs1 = "scripts/wsl_autostart.ps1"

// wslAutostartFacts: the WSL autostart task, its payload and the status lines
// that judge it keep what tests/unit/test_wsl_autostart.py's text checks held.
// Findings name the removed test.
func wslAutostartFacts() Rule {
	wslAutostartFactList := []scriptFact{
		fact("test_installer_registers_logon_autostart_task",
			has(gcInstallWin, "dotfiles-wsl-autostart", "-AtLogOn", "IgnoreNew", "wsl_autostart.ps1")),
		fact("test_installer_bakes_distro_into_the_task_command_line",
			matches(gcInstallWin, `-Distro \{\d\}'[^\n]*\$Distro\)`)),
		fact("test_installer_starts_both_tasks_through_run_hidden",
			matches(gcInstallWin, gcTaskAction, autostartTaskAction),
			lacks(gcInstallWin, "-Execute (Get-Command powershell.exe).Source")),
		fact("test_installer_copies_the_launcher_before_it_removes_any_task",
			order(gcInstallWin, "Install-RunHidden", "Unregister-ScheduledTask")),
		fact("test_installers_never_stop_a_running_task",
			lacks(gcInstallWin, "Stop-ScheduledTask"),
			lacks(runnerWatchdogWin, "Stop-ScheduledTask")),
		fact("test_installer_does_not_claim_the_smoke_fire_proves_recovery", has(gcInstallWin, "after the next reboot")),
		fact("test_installer_survives_an_unreplaceable_s4u_task", has(gcInstallWin, "keeping it as-is")),
		fact("test_bash_dispatcher_passes_the_resolved_distro", has(gcInstallSh, `-Distro "$_distro"`)),
		fact("test_payload_is_fail_open_on_wsl_list_errors", has(autostartPs1, "$ErrorActionPreference = 'Continue'", "WSL_UTF8")),
		fact("test_payload_matches_the_distro_exactly", has(autostartPs1, "-contains $Distro", "--quiet")),
		fact("test_payload_ends_as_a_blocking_keepalive_client", has(autostartPs1, "dotfiles-wsl-keepalive", "keepaliv[e]")),
		fact("test_installer_gives_the_keepalive_task_no_time_limit",
			has(gcInstallWin, "-ExecutionTimeLimit (New-TimeSpan -Seconds 0)")),
		fact("test_payload_enforces_the_systemd_contract", has(autostartPs1, "is-system-running", "list-units")),
	}
	return factRule(
		"wsl-autostart-facts",
		"the WSL autostart task starts once per logon through run-hidden, never stops a running task, and its payload keeps the distro alive with one keepalive",
		[]string{gcInstallWin, gcInstallSh, autostartPs1, runnerWatchdogWin},
		wslAutostartFactList,
	)
}

// The two task actions; PowerShell's line continuation is a backtick, which a
// Go raw string cannot hold.
const (
	gcTaskAction = `\$action = New-ScheduledTaskAction ` + "\x60" + `\s+-Execute \$runHidden ` + "\x60" + `\s+` +
		`-Argument \('"\{0\}" -NoProfile -NonInteractive -ExecutionPolicy Bypass ` +
		`-File "\{1\}" -Retention \{2\}' -f \$powershell, \$payload, \$Retention\)`
	autostartTaskAction = `\$autoAction = New-ScheduledTaskAction ` + "\x60" + `\s+-Execute \$runHidden ` + "\x60" + `\s+` +
		`-Argument \('"\{0\}" -NoProfile -NonInteractive -ExecutionPolicy Bypass ` +
		`-File "\{1\}" -Distro \{2\}' -f \$powershell, \$autoPayload, \$Distro\)`
)
