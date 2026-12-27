"""Exercise bootstrap authorization with stubbed commands; nothing is deployed.

An existing checkout needs the expected origin. Only a stricter execution policy
may be lowered to CurrentUser RemoteSigned (ADR-0039). The justfile of the
checkout names the oldest `just` it accepts; with an older one no recipe runs, so
the chain must not start.
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
from pathlib import Path

import pytest
from _pwsh import resolve_pwsh

ROOT = Path(__file__).resolve().parents[2]
BOOTSTRAP = ROOT / "bootstrap.ps1"
PWSH = resolve_pwsh(os.environ) or shutil.which("powershell")
OURS = "https://github.com/hironow/dotfiles.git"
STRANGER = "https://github.com/someone/dotfiles.git"

needs_pwsh = pytest.mark.skipif(
    PWSH is None, reason="needs PowerShell to run bootstrap.ps1"
)


def test_parses_as_valid_powershell() -> None:
    if PWSH is None:
        pytest.skip("no PowerShell available to parse-check bootstrap.ps1")
    check = (
        "$t=$null;$e=$null;"
        "[System.Management.Automation.Language.Parser]::ParseFile("
        f"'{BOOTSTRAP}',[ref]$t,[ref]$e)|Out-Null;"
        "if($e.Count -gt 0){$e|ForEach-Object{$_.ToString()};exit 1}"
    )
    proc = subprocess.run(
        [PWSH, "-NoProfile", "-Command", check],
        capture_output=True,
        text=True,
        check=False,
        encoding="utf-8",
        errors="replace",
    )
    assert proc.returncode == 0, (
        "bootstrap.ps1 has PowerShell syntax errors:\n" + proc.stdout
    )


# Shadows for every command bootstrap.ps1 reaches before the Git Bash step.
# Functions win over cmdlets and programs; none of these names is a module
# function, so no auto-import can replace them. `cmd /c 'scoop prefix git'`
# is the boundary: the run stops there, before Git Bash and the just chain.
WRAPPER = r"""
$ErrorActionPreference = 'Stop'
$global:S = Get-Content -Raw -LiteralPath '__SETTINGS__' | ConvertFrom-Json
$global:Calls = [System.Collections.Generic.List[string]]::new()
function global:Record([string]$What) { $global:Calls.Add($What) }
$present = @('podman', 'scoop', 'git', 'just', 'jq', 'mise', 'pwsh')
function global:Get-Command {
    [CmdletBinding()]
    param([Parameter(Position = 0)][string]$Name)
    if ($Name -in @('podman', 'scoop', 'git', 'just', 'jq', 'mise', 'pwsh')) {
        return [pscustomobject]@{ Name = $Name; Source = "fake\$Name.exe" }
    }
    throw "UNEXPECTED Get-Command $Name"
}
function global:podman {
    $global:LASTEXITCODE = 0
    if (($args -join ' ') -ne '--version') { throw 'UNEXPECTED podman' }
    Record 'podman --version'
    'podman version 5.8.0'
}
function global:Get-ItemProperty {
    [CmdletBinding()]
    param([string]$LiteralPath, [string]$Name)
    $key = 'Registry::HKEY_LOCAL_MACHINE\SOFTWARE\Microsoft\Windows\CurrentVersion\AppModelUnlock'
    if ($LiteralPath -ne $key -or $Name -ne 'AllowDevelopmentWithoutDevLicense') {
        throw "UNEXPECTED Get-ItemProperty $LiteralPath $Name"
    }
    if ($null -eq $global:S.developer) { return }
    [pscustomobject]@{ AllowDevelopmentWithoutDevLicense = $global:S.developer }
}
function global:Get-ExecutionPolicy {
    param([string]$Scope)
    Record "Get-ExecutionPolicy -Scope $Scope"
    $global:S.policy
}
function global:Set-ExecutionPolicy {
    param([Parameter(Position = 0)][string]$ExecutionPolicy, [string]$Scope, [switch]$Force)
    Record "Set-ExecutionPolicy -Scope $Scope $ExecutionPolicy"
}
function global:cmd {
    $line = $args -join ' '
    Record "cmd $line"
    if ($line -eq '/c scoop prefix just') { $global:LASTEXITCODE = 1; return }
    if ($line -eq '/c scoop prefix git') { throw 'EXPECTED the Git Bash step' }
    throw "UNEXPECTED cmd $line"
}
function global:just {
    if (($args -join ' ') -ne '--version') { throw 'UNEXPECTED just' }
    $global:LASTEXITCODE = 0
    "just $($global:S.just)"
}
function global:Get-Content {
    [CmdletBinding()]
    param([string]$LiteralPath, [switch]$Raw)
    if ($LiteralPath -notlike '*dotfiles?justfile') { throw "UNEXPECTED Get-Content $LiteralPath" }
    Record 'Get-Content the justfile'
    $global:S.justfile
}
function global:Test-Path {
    param([Parameter(Position = 0)][string]$Path)
    if ($Path -notlike '*dotfiles?.git') { throw "UNEXPECTED Test-Path $Path" }
    Record 'Test-Path the clone'
    [bool]$global:S.cloned
}
function global:git {
    $line = $args -join ' '
    Record "git $line"
    $global:LASTEXITCODE = 0
    if ($line -like '-C * remote get-url origin') { return $global:S.origin }
    if ($line -like 'clone *') { return }
    throw "UNEXPECTED git $line"
}
foreach ($n in @('Invoke-RestMethod', 'Invoke-Expression', 'Invoke-WebRequest', 'winget', 'Start-Process')) {
    Set-Item -Path "function:global:$n" -Value ([scriptblock]::Create("throw 'UNEXPECTED $n'"))
}
foreach ($n in @('Get-Command', 'podman', 'Get-ItemProperty', 'Get-ExecutionPolicy', 'Set-ExecutionPolicy', 'cmd', 'just', 'Get-Content', 'Test-Path', 'git', 'Invoke-RestMethod', 'Invoke-Expression', 'winget', 'Start-Process')) {
    $c = Microsoft.PowerShell.Core\Get-Command -Name $n -CommandType Function -ErrorAction SilentlyContinue
    if (-not $c -or $c.Module) { throw "SHADOW FAILED $n" }
}
try {
    & '__SCRIPT__'
    Record 'finished'
} catch {
    if ($_.Exception.Message -like 'EXPECTED*') { Record 'stopped at the Git Bash step' }
    else { Record ('error: ' + $_.Exception.Message) }
}
'RECEIPT=' + (ConvertTo-Json -InputObject @($global:Calls) -Compress)
"""


def _ps_literal(text: object) -> str:
    """Text for inside a PowerShell single-quoted string."""
    return str(text).replace("'", "''")


def run_bootstrap(
    tmp_path: Path,
    script: Path,
    *,
    origin: str,
    cloned: bool = True,
    policy: str = "RemoteSigned",
    developer: int | None = 1,
    just: str = "1.59.0",
    justfile: str = 'set minimum-version := "1.59.0"\n',
) -> list[str]:
    """Run `script` (bootstrap.ps1 or a copy) and return the calls it made."""
    assert PWSH is not None
    settings = tmp_path / "settings.json"
    settings.write_text(
        json.dumps(
            {
                "origin": origin,
                "cloned": cloned,
                "policy": policy,
                "developer": developer,
                "just": just,
                "justfile": justfile,
            }
        ),
        encoding="utf-8",
    )
    wrapper = tmp_path / "wrapper.ps1"
    wrapper.write_text(
        WRAPPER.replace("__SETTINGS__", _ps_literal(settings)).replace(
            "__SCRIPT__", _ps_literal(script)
        ),
        # A BOM: Windows PowerShell 5.1 reads a BOM-less file as ANSI, and
        # the wrapper holds paths, which may not be ASCII.
        encoding="utf-8-sig",
    )
    done = subprocess.run(
        [
            PWSH,
            "-NoProfile",
            "-NonInteractive",
            "-ExecutionPolicy",
            "Bypass",
            "-File",
            str(wrapper),
        ],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
        timeout=120,
        env={**os.environ, "HOME": str(tmp_path), "DOTFILES_HOST": "windows"},
    )
    receipt = [line for line in done.stdout.splitlines() if line.startswith("RECEIPT=")]
    assert done.returncode == 0 and receipt, done.stdout + done.stderr
    return json.loads(receipt[-1].removeprefix("RECEIPT="))


def check_stranger_clone_is_refused(tmp_path: Path, script: Path) -> None:
    calls = run_bootstrap(tmp_path, script, origin=STRANGER)
    errors = [c for c in calls if c.startswith("error: ")]
    assert len(errors) == 1 and "refusing to deploy" in errors[0], calls
    assert "cmd /c scoop prefix git" not in calls, (
        "the run went on past the origin check"
    )
    assert not any(c.startswith("git clone") for c in calls), calls


def check_own_clone_goes_on(tmp_path: Path, script: Path) -> None:
    calls = run_bootstrap(tmp_path, script, origin=OURS)
    assert calls[-1] == "stopped at the Git Bash step", calls
    assert any(c.endswith(" remote get-url origin") for c in calls), calls


def check_strict_policy_is_lowered_for_the_user_only(
    tmp_path: Path, script: Path
) -> None:
    calls = run_bootstrap(tmp_path, script, origin=OURS, policy="Restricted")
    sets = [c for c in calls if c.startswith("Set-ExecutionPolicy")]
    assert sets == ["Set-ExecutionPolicy -Scope CurrentUser RemoteSigned"], calls
    assert calls[-1] == "stopped at the Git Bash step", calls


def check_open_policy_is_left_alone(tmp_path: Path, script: Path) -> None:
    calls = run_bootstrap(tmp_path, script, origin=OURS, policy="RemoteSigned")
    assert "Get-ExecutionPolicy -Scope CurrentUser" in calls, calls
    assert not [c for c in calls if c.startswith("Set-ExecutionPolicy")], calls


@needs_pwsh
@pytest.mark.parametrize("developer", [0, None], ids=["off", "never set"])
def test_a_machine_without_developer_mode_is_left_as_it_is(
    tmp_path: Path, developer: int | None
) -> None:
    calls = run_bootstrap(tmp_path, BOOTSTRAP, origin=OURS, developer=developer)
    assert len(calls) == 1 and calls[0].startswith("error: "), calls
    assert "turn on Developer Mode (Settings, For developers)" in calls[0]


@needs_pwsh
def test_a_stranger_clone_is_never_deployed(tmp_path: Path) -> None:
    check_stranger_clone_is_refused(tmp_path, BOOTSTRAP)


@needs_pwsh
def test_a_clone_of_dotfiles_goes_on_to_git_bash(tmp_path: Path) -> None:
    check_own_clone_goes_on(tmp_path, BOOTSTRAP)


@needs_pwsh
def test_a_strict_policy_is_lowered_to_remotesigned_for_the_user(
    tmp_path: Path,
) -> None:
    check_strict_policy_is_lowered_for_the_user_only(tmp_path, BOOTSTRAP)


@needs_pwsh
def test_an_open_policy_is_left_alone(tmp_path: Path) -> None:
    check_open_policy_is_left_alone(tmp_path, BOOTSTRAP)


@needs_pwsh
@pytest.mark.parametrize(
    ("needed", "just", "goes_on"),
    [
        ("1.59.0", "1.58.0", False),
        ("1.59.0", "1.59.0", True),
        ("1.59.0", "1.60.0", True),
        ("1.9.0", "1.10.0", True),
        ("2.0.0", "1.59.0", False),
    ],
)
def test_the_justfile_says_how_old_just_may_be(
    tmp_path: Path, needed: str, just: str, goes_on: bool
) -> None:
    justfile = f'# a comment\r\nset minimum-version := "{needed}"\r\n'
    calls = run_bootstrap(
        tmp_path, BOOTSTRAP, origin=OURS, just=just, justfile=justfile
    )
    if goes_on:
        assert calls[-1] == "stopped at the Git Bash step", calls
        return
    assert calls[-1].startswith("error: "), calls
    for part in (just, needed, "scoop update just"):
        assert part in calls[-1]
    assert "cmd /c scoop prefix git" not in calls, "the chain must not start"


@needs_pwsh
def test_a_new_machine_is_judged_by_the_justfile_it_cloned(tmp_path: Path) -> None:
    calls = run_bootstrap(tmp_path, BOOTSTRAP, origin=OURS, cloned=False)
    clone = next(i for i, call in enumerate(calls) if call.startswith("git clone "))
    assert calls.index("Get-Content the justfile") > clone, calls
    assert calls[-1] == "stopped at the Git Bash step", calls


@needs_pwsh
def test_an_old_checkout_that_names_no_version_must_be_pulled(tmp_path: Path) -> None:
    calls = run_bootstrap(tmp_path, BOOTSTRAP, origin=OURS, justfile="default:\n")
    assert calls[-1].startswith("error: ") and "pull" in calls[-1], calls
