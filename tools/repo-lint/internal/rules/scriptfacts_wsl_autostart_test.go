package rules

import (
	"strings"
	"testing"
)

// gcInstallWinFixture uses BACKTICK for PowerShell's line continuation, which
// a Go raw string cannot hold.
var gcInstallWinFixture = strings.ReplaceAll(`$autoPayload = Join-Path $here 'wsl_autostart.ps1'
$runHidden = Install-RunHidden -Source x
Unregister-ScheduledTask -TaskName $TaskName -Confirm:$false -ErrorAction Stop
Write-Host "scheduled task: $TaskName exists but cannot be replaced unelevated; keeping it as-is"
$action = New-ScheduledTaskAction BACKTICK
    -Execute $runHidden BACKTICK
    -Argument ('"{0}" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "{1}" -Retention {2}' -f $powershell, $payload, $Retention)
$autoAction = New-ScheduledTaskAction BACKTICK
    -Execute $runHidden BACKTICK
    -Argument ('"{0}" -NoProfile -NonInteractive -ExecutionPolicy Bypass -File "{1}" -Distro {2}' -f $powershell, $autoPayload, $Distro)
$autoTrigger = New-ScheduledTaskTrigger -AtLogOn -User $me
$autoSettings = New-ScheduledTaskSettingsSet -MultipleInstances IgnoreNew -ExecutionTimeLimit (New-TimeSpan -Seconds 0)
Register-ScheduledTask -TaskName 'dotfiles-wsl-autostart' -Action $autoAction -Settings $autoSettings
Start-ScheduledTask -TaskName $AutostartTaskName
Write-Host "the proof is 'just status' after the next reboot"
`, "BACKTICK", "\x60")

const gcInstallShFixture = `powershell.exe -NoProfile -File "$ps1" -Distro "$_distro"
`

const autostartFixture = `$ErrorActionPreference = 'Continue'
$env:WSL_UTF8 = '1'
$raw = & $WslExe --list --quiet --running 2>$null
if ($running -contains $Distro) { Write-Log 'already running' }
& $WslExe -d $Distro -e sh -c "pgrep -f 'dotfiles-wsl-keepaliv[e]' >/dev/null"
$state = & $WslExe -d $Distro -u root -e systemctl is-system-running
$units = & $WslExe -d $Distro -u root -e systemctl list-units --type=service 'actions.runner.*'
& $WslExe -d $Distro -e sh -c ': dotfiles-wsl-keepalive; while :; do sleep 3600; done'
`

const autostartWatchdogFixture = `Start-ScheduledTask -TaskName $runnerTask
`

func wslAutostartBase() Inputs {
	return Inputs{
		gcInstallWin:      gcInstallWinFixture,
		gcInstallSh:       gcInstallShFixture,
		autostartPs1:      autostartFixture,
		runnerWatchdogWin: autostartWatchdogFixture,
	}
}

func TestWslAutostartFacts(t *testing.T) {
	g, a := gcInstallWin, autostartPs1
	runCases(t, wslAutostartFacts(), wslAutostartBase, []ruleCase{
		{"the task fires at boot", edit(g, "-AtLogOn -User $me", "-AtStartup"), "test_installer_registers_logon_autostart_task"},
		{"the distro is left to the environment", edit(g, "-f $powershell, $autoPayload, $Distro)", "-f $powershell, $autoPayload, $env:RUNNER_GC_WSL_DISTRO)"), "test_installer_bakes_distro_into_the_task_command_line"},
		{"the GC task starts powershell.exe itself", edit(g, "$action = New-ScheduledTaskAction \x60\n    -Execute $runHidden", "$action = New-ScheduledTaskAction \x60\n    -Execute (Get-Command powershell.exe).Source"), "test_installer_starts_both_tasks_through_run_hidden"},
		{"the task is removed before the copy", edit(g, "$runHidden = Install-RunHidden -Source x\nUnregister-ScheduledTask -TaskName $TaskName -Confirm:$false -ErrorAction Stop\n", "Unregister-ScheduledTask -TaskName $TaskName -Confirm:$false -ErrorAction Stop\n$runHidden = Install-RunHidden -Source x\n"), "test_installer_copies_the_launcher_before_it_removes_any_task"},
		{"the installer stops the keepalive", edit(g, "Start-ScheduledTask -TaskName $AutostartTaskName", "Stop-ScheduledTask -TaskName $AutostartTaskName\nStart-ScheduledTask -TaskName $AutostartTaskName"), "test_installers_never_stop_a_running_task"},
		{"the watchdog stops the runner task", edit(runnerWatchdogWin, "Start-ScheduledTask -TaskName $runnerTask", "Stop-ScheduledTask -TaskName $runnerTask\nStart-ScheduledTask -TaskName $runnerTask"), "test_installers_never_stop_a_running_task"},
		{"the smoke fire is called proof", edit(g, "after the next reboot", "now"), "test_installer_does_not_claim_the_smoke_fire_proves_recovery"},
		{"an S4U task stops the install", edit(g, "keeping it as-is", "giving up"), "test_installer_survives_an_unreplaceable_s4u_task"},
		{"the dispatcher drops the distro", edit(gcInstallSh, `-Distro "$_distro"`, `-Distro Ubuntu`), "test_bash_dispatcher_passes_the_resolved_distro"},
		{"wsl.exe's exit throws", edit(a, "$ErrorActionPreference = 'Continue'", "$ErrorActionPreference = 'Stop'"), "test_payload_is_fail_open_on_wsl_list_errors"},
		{"a sibling distro matches", edit(a, "-contains $Distro", "-match $Distro"), "test_payload_matches_the_distro_exactly"},
		{"the probe matches itself", edit(a, "keepaliv[e]", "keepalive"), "test_payload_ends_as_a_blocking_keepalive_client"},
		{"the keepalive task times out", edit(g, "-ExecutionTimeLimit (New-TimeSpan -Seconds 0)", "-ExecutionTimeLimit (New-TimeSpan -Hours 72)"), "test_installer_gives_the_keepalive_task_no_time_limit"},
		{"a runner unit is not counted", edit(a, "list-units --type=service", "is-active"), "test_payload_enforces_the_systemd_contract"},
	})
}
