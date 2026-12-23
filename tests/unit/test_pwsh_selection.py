"""Choosing and starting the PowerShell that the PowerShell tests run."""

from __future__ import annotations

import os
import subprocess
import sys
from pathlib import Path

import pytest
from _pwsh import resolve_pwsh


def test_dotfiles_test_pwsh_selects_the_runtime():
    chosen = resolve_pwsh({"DOTFILES_TEST_PWSH": sys.executable})
    assert chosen is not None and Path(chosen).samefile(sys.executable)


def test_dotfiles_test_pwsh_must_name_an_executable(tmp_path):
    for override in (str(tmp_path / "missing"), str(tmp_path), ""):
        with pytest.raises(RuntimeError, match="DOTFILES_TEST_PWSH"):
            resolve_pwsh({"DOTFILES_TEST_PWSH": override})


def test_dotfiles_test_pwsh_wins_over_the_gc_alias(tmp_path):
    environ = {
        "DOTFILES_TEST_PWSH": sys.executable,
        "PODMAN_GC_TEST_PWSH": str(tmp_path / "missing"),
    }
    chosen = resolve_pwsh(environ)
    assert chosen is not None and Path(chosen).samefile(sys.executable)


PWSH = resolve_pwsh(os.environ)


@pytest.mark.skipif(
    PWSH is None or sys.platform == "win32",
    reason="needs PowerShell 7 off Windows, where no variable moves its cache folder",
)
def test_a_started_pwsh_leaves_no_startup_profile(tmp_path):
    """Workers start pwsh at the same time. When one replays the shared startup
    profile while another writes it, .NET aborts (PowerShell#26528)."""
    assert PWSH is not None
    proc = subprocess.run(
        [PWSH, "-NoProfile", "-NonInteractive", "-Command", "'started'"],
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        env={**os.environ, "XDG_CACHE_HOME": str(tmp_path)},
        timeout=60,
        check=False,
    )
    assert (proc.returncode, proc.stdout.strip()) == (0, "started"), proc.stderr
    assert list(tmp_path.rglob("StartupProfileData*")) == []
