"""Jev PowerShell launchers are installed for the native Windows bootstrap."""

import os
import re
import shutil
import subprocess
import sys
import textwrap
from pathlib import Path

import pytest
from _ps_profile import needs_bash, run_lib
from _pwsh import resolve_pwsh
from _zsh_startup import run_zsh

ROOT = Path(__file__).resolve().parents[2]


def _jev_block() -> str:
    """The block deploy writes into the PowerShell profile."""
    result = run_lib("ps_profile_jev_block")
    assert result.returncode == 0, result.stderr
    return result.stdout


@needs_bash
def test_powershell_function_syntax() -> None:
    pwsh = resolve_pwsh(os.environ)
    if not pwsh:
        pytest.skip("PowerShell unavailable; Windows CI runs this")
    functions = _jev_block()
    parser = (
        "$tokens=$null; $errors=$null; "
        "[System.Management.Automation.Language.Parser]::ParseInput($env:JEV_FUNCTIONS, "
        "[ref]$tokens, [ref]$errors) | Out-Null; "
        "if ($errors.Count -ne 0) { $errors | Out-String | Write-Error; exit 1 }"
    )
    env = os.environ.copy()
    env["JEV_FUNCTIONS"] = functions
    result = subprocess.run(
        [pwsh, "-NoProfile", "-Command", parser],
        env=env,
        text=True,
        capture_output=True,
        check=False,
        encoding="utf-8",
        errors="replace",
    )
    assert result.returncode == 0, result.stderr
    # Without the binary the host still starts, with the task forwarded.
    invoke = (
        "function Test-Path { $false }; "  # no binary: take the fallback
        "function pi { $global:seen = @($args) }; "
        "Invoke-Expression $env:JEV_FUNCTIONS; "
        "j-pi 'hello world'; "
        "if ($global:seen[-1] -ne 'hello world') { exit 1 }"
    )
    called = subprocess.run(
        [pwsh, "-NoProfile", "-Command", invoke],
        env=env,
        text=True,
        capture_output=True,
        check=False,
        encoding="utf-8",
        errors="replace",
    )
    assert called.returncode == 0, called.stderr


@needs_bash
@pytest.mark.parametrize(
    ("call", "forwarded"),
    [
        ("j-cc -r abc 'next step'", ["-r", "abc", "next step"]),
        ("j-pi --continue", ["--continue"]),
        ("j-cc --resume=abc", ["--resume=abc"]),
    ],
)
def test_powershell_forwards_the_resume_flags(call: str, forwarded: list[str]) -> None:
    # A function without a param block leaves -r / --continue in $args, so
    # they reach the host as it would read them
    pwsh = resolve_pwsh(os.environ)
    if not pwsh:
        pytest.skip("PowerShell unavailable; Windows CI runs this")
    env = os.environ.copy()
    env["JEV_FUNCTIONS"] = _jev_block()
    invoke = (
        "$WarningPreference = 'SilentlyContinue'; "
        "function Test-Path { $false }; "  # no binary: take the fallback
        "function claude { $global:seen = @($args) }; "
        "function pi { $global:seen = @($args) }; "
        "Invoke-Expression $env:JEV_FUNCTIONS; "
        f"{call}; "
        f"($global:seen | Select-Object -Last {len(forwarded)}) -join '|'"
    )
    called = subprocess.run(
        [pwsh, "-NoProfile", "-Command", invoke],
        env=env,
        text=True,
        capture_output=True,
        check=False,
        encoding="utf-8",
        errors="replace",
    )
    assert called.returncode == 0, called.stderr
    assert called.stdout.strip() == "|".join(forwarded)


def test_the_zsh_launchers_are_short_names(tmp_path: Path) -> None:
    # run_zsh leaves only fakes on PATH, so the launcher is made here.
    launcher = tmp_path / "home/dotfiles/output/jev/jev"
    launcher.parent.mkdir(parents=True)
    launcher.write_text(
        '#!/bin/sh\nprintf "%s\\0" "$0" "$@"\n',
        encoding="utf-8",
        newline="\n",
    )
    launcher.chmod(0o755)
    output = run_zsh(
        tmp_path,
        r"""
source "$1"
(( $+functions[j-cc] && $+functions[j-pi] )) || exit 41
(( ! $+functions[jev-claude] && ! $+functions[jev-pi] )) || exit 42
j-cc 'two words' '' '日本語 ✅'
j-pi 'two words' '' '日本語 ✅'
""",
    )
    assert output.split("\0") == [
        str(launcher),
        "launch",
        "claude",
        "two words",
        "",
        "日本語 ✅",
        str(launcher),
        "launch",
        "pi",
        "two words",
        "",
        "日本語 ✅",
        "",
    ]


BEGIN = "# >>> dotfiles managed block: Jev launchers >>>"
END = "# <<< end dotfiles managed block <<<"
OTHER = "# >>> dotfiles managed block: mise activate >>>\nactivate\n" + END
STALE = f"{BEGIN}\nfunction jev-claude {{ }}\n{END}"


@needs_bash
@pytest.mark.parametrize("eol", ["\n", "\r\n"], ids=["lf", "crlf"])
def test_the_state_of_the_block_is_known(tmp_path: Path, eol: str) -> None:
    current = _jev_block()
    for state, text in {
        "current": f"$x = 1\n\n{current}{OTHER}\n",
        "stale": f"$x = 1\n\n{STALE}\n{OTHER}\n",
        "absent": f"$x = 1\n{OTHER}\n",
        "unclosed": f"{BEGIN}\nfunction j-cc {{ }}\n$x = 1\n{OTHER}\n",
    }.items():
        profile = tmp_path / f"{state}.ps1"
        profile.write_bytes(text.replace("\n", eol).encode("utf-8"))
        result = run_lib(f'ps_profile_jev_state "{profile.as_posix()}"')
        assert result.returncode == 0, result.stderr
        assert result.stdout.strip() == state


def _refresh(profile: str) -> str:
    awk = shutil.which("awk")
    if not awk:
        pytest.skip("awk unavailable")
    result = subprocess.run(
        [
            awk,
            "-v",
            f"b={BEGIN}",
            "-v",
            f"e={END}",
            "-f",
            str(ROOT / "scripts/drop_managed_block.awk"),
        ],
        input=profile,
        text=True,
        capture_output=True,
        check=False,
        encoding="utf-8",
        errors="replace",
    )
    assert result.returncode == 0, result.stderr
    return result.stdout


def test_the_stale_block_is_dropped_and_other_blocks_are_kept() -> None:
    profile = f"$x = 1\n\n{OTHER}\n\n{STALE}\n"
    out = _refresh(profile)
    assert "jev-claude" not in out and BEGIN not in out
    assert "$x = 1" in out and OTHER in out


def test_refreshing_does_not_pile_up_blank_lines() -> None:
    block = f"\n{BEGIN}\nfunction j-cc {{ }}\n{END}\n"
    profile = f"$x = 1\n{block}"
    for _ in range(3):
        profile = _refresh(profile) + block
    assert profile.count("function j-cc") == 1
    assert "\n\n\n" not in profile


@pytest.mark.parametrize("fail_at", ["just", "uvx", ""])
def test_windows_ci_cannot_mask_a_native_failure(tmp_path: Path, fail_at: str) -> None:
    pwsh = resolve_pwsh(os.environ)
    if not pwsh:
        pytest.skip("PowerShell unavailable; Windows CI runs this")
    workflow = (ROOT / ".github/workflows/unit-test.yaml").read_text(encoding="utf-8")
    matches = re.findall(
        r"^      - name: Check PowerShell launchers and HOME-less justfile\n"
        r"        shell: pwsh\n        run: \|\n((?:          [^\n]*\n)+)",
        workflow,
        re.MULTILINE,
    )
    assert len(matches) == 1, "missing or ambiguous Windows check step"
    body = textwrap.dedent(matches[0])
    guard = "$PSNativeCommandUseErrorActionPreference = $true"
    assert body.count(guard) == 1
    trace = tmp_path / "calls.txt"
    script = tmp_path / "ci-check.ps1"
    env = os.environ | {
        "JEV_CI_CALLS": str(trace),
        "JEV_CI_PYTHON": sys.executable,
        "JEV_CI_FAIL": fail_at,
    }
    # Each fake command invokes a real native process; no throw/exit in the
    # functions can accidentally make the old workflow pass this regression.
    functions = "\n".join(
        f"function {command} {{\n"
        f"  Add-Content -LiteralPath $env:JEV_CI_CALLS -Value '{command}'\n"
        "  & $env:JEV_CI_PYTHON -c "
        f'\'import os, sys; sys.exit(23 if os.environ["JEV_CI_FAIL"] == "{command}" else 0)\'\n'
        "}\n"
        for command in ("just", "uvx", "bun")
    )
    for hardened in [True, False] if fail_at else [True]:
        trace.unlink(missing_ok=True)
        tested = body if hardened else body.replace(guard, "")
        # Match GitHub's pwsh wrapper; the extracted body alone must enable
        # native fail-fast. Removing its guard is the negative control.
        script.write_text(
            "$ErrorActionPreference = 'Stop'\n"
            + functions
            + tested
            + "\nif (Test-Path variable:\\LASTEXITCODE) { exit $LASTEXITCODE }\n",
            encoding="utf-8",
        )
        result = subprocess.run(
            [pwsh, "-NoProfile", "-NonInteractive", "-File", str(script)],
            env=env,
            capture_output=True,
            text=True,
            encoding="utf-8",
            errors="replace",
            timeout=30,
            check=False,
        )
        calls = trace.read_text(encoding="utf-8").splitlines()
        if hardened and fail_at:
            assert result.returncode != 0, result.stdout + result.stderr
            assert calls == (["just"] if fail_at == "just" else ["just", "uvx"])
        else:
            assert result.returncode == 0, result.stdout + result.stderr
            assert calls == ["just", "uvx", "bun"]
