<#
.SYNOPSIS
    Starts `disk-gc runner` for the Windows runner (ADR 0035).

.DESCRIPTION
    The sweep itself is tools/disk-gc (Go). This file stays at this path
    because the runner's .env and the hourly scheduled task of installed
    machines point to it: the runner accepts only a path ending in .sh, .ps1
    or .js as a hook, so the program cannot be registered directly. A machine
    that only pulls this repository keeps answering and never fails a job,
    but it deletes nothing on the Windows side until the build is made
    again: a build from before this script starts this script in turn.

    It passes --job-end, so the sweep leaves out the workers among its own
    ancestors. That is right for the job-completed hook, which Runner.Worker
    itself starts, and harmless for the hourly task, which has no worker
    above it. `just runner-gc` starts the program directly instead, because a
    sweep from a step of a job must count every worker.

    A hook that fails fails the job, so this exits 0 whatever happens.

.NOTES
    Keep this file ASCII-only. Windows PowerShell 5.1 reads a BOM-less UTF-8
    script as ANSI, and the task log is the only trace an unattended run
    leaves.
#>
[CmdletBinding()]
param(
    # The hourly task of an installed machine passes -Retention. The sweep
    # reads the settings from the environment, so they are handed over there.
    [string]$Retention,
    [string]$KeepTagPrefix,
    [string]$RunnerRoot,
    [Alias("SkipDocker")]
    [switch]$SkipPodman,
    [switch]$PodmanOnly,
    [switch]$DryRun,
    [switch]$Force,
    # Whatever else an older installation passes is ignored, not an error:
    # this script must never fail a job over an argument.
    [Parameter(ValueFromRemainingArguments = $true)]
    [string[]]$Rest
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Continue'

# A build from before this script sweeps Windows by starting this script, so
# the two would start each other without end. The mark below is set for the
# build and for everything it starts.
if ($env:RUNNER_GC_LAUNCHED) {
    Write-Host '[runner-gc-win] the build is older than this script; nothing deleted (run: just runner-gc-install)'
    exit 0
}

$exe = Join-Path (Split-Path -Parent $PSScriptRoot) 'output\disk-gc\disk-gc.exe'
if (-not (Test-Path -LiteralPath $exe)) {
    Write-Host "[runner-gc-win] $exe is not built; nothing deleted (run: just runner-gc-install)"
    exit 0
}

$settings = @{ RUNNER_GC_LAUNCHED = '1' }
if ($Retention) { $settings['RUNNER_GC_RETENTION'] = $Retention }
if ($KeepTagPrefix) { $settings['RUNNER_GC_KEEP_TAG_PREFIX'] = $KeepTagPrefix }
if ($RunnerRoot) { $settings['RUNNER_GC_ROOT'] = $RunnerRoot }
if ($PodmanOnly) { $settings['RUNNER_GC_PODMAN_ONLY'] = '1' }
if ($DryRun) { $settings['RUNNER_GC_DRY_RUN'] = '1' }
if ($Force) { $settings['RUNNER_GC_FORCE'] = '1' }
if ($SkipPodman) {
    # The Go sweep has no such switch: its Podman stage deletes nothing that
    # a job uses, and leaving it out would only let the engine grow.
    Write-Host '[runner-gc-win] -SkipPodman is gone; the Podman stage runs'
}

# A person may start this script from a PowerShell window, whose environment
# outlives it. What is handed over goes back afterwards, so that neither the
# mark nor -Force reaches the next call.
$before = @{}
foreach ($name in $settings.Keys) {
    $before[$name] = [Environment]::GetEnvironmentVariable($name)
}
try {
    foreach ($name in $settings.Keys) {
        Set-Item -LiteralPath "Env:$name" -Value $settings[$name]
    }
    & $exe runner --job-end
    if ($LASTEXITCODE -ne 0) {
        Write-Host "[runner-gc-win] the sweep ended with $LASTEXITCODE; the job goes on"
    }
} finally {
    foreach ($name in $before.Keys) {
        if ($null -eq $before[$name]) {
            Remove-Item -LiteralPath "Env:$name" -ErrorAction SilentlyContinue
        } else {
            Set-Item -LiteralPath "Env:$name" -Value $before[$name]
        }
    }
}
exit 0
