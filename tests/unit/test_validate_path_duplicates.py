"""Checks for the `validate-path-duplicates` justfile recipe.

Why this exists
---------------
Seen live 2026-08-17: with the Windows PATH leaking into WSL
(`appendWindowsPath=true` default) the duplicate scan globbed every
`/mnt/<drive>/...` directory over the 9p filesystem — thousands of
System32 files at network-share latency — and `just doctor` appeared to
hang (>2 min). The recipe already skips native Windows for exactly this
reason ("System32 glob too slow"); WSL reaches the same directories
through `/mnt` and must skip them too. Windows-leak detection is not
lost: the sibling `validate-path-windows` check owns that finding.

Host-side (tests/unit/, `just ci`), same harness as
test_validate_path_windows.py.
"""

from __future__ import annotations

import os
import shutil
import subprocess
import sys
from pathlib import Path

import pytest
from _bash_hook import bash_path

ROOT = Path(__file__).resolve().parents[2]
JUSTFILE = ROOT / "justfile"


@pytest.fixture
def just_binary() -> str:
    if sys.platform == "win32":
        pytest.skip("shebang recipes need a Unix-style PATH; runs on Linux/WSL/CI")
    just = shutil.which("just")
    if just is None:
        pytest.skip("just not on PATH")
    return just


def test_detects_duplicates_across_dirs(just_binary: str, tmp_path: Path) -> None:
    """Two dirs shipping the same executable name -> exit 2, name surfaced.
    Pins that the /mnt skip does not silence real (non-mnt) duplicates."""
    dir_a = tmp_path / "a"
    dir_b = tmp_path / "b"
    for d in (dir_a, dir_b):
        d.mkdir()
        exe = d / "dupcmd"
        exe.write_text("#!/bin/sh\n", encoding="utf-8")
        exe.chmod(0o755)
    env = {
        "PATH": f"{bash_path(Path(just_binary).parent)}:/usr/bin:/bin:/usr/local/bin",
        "HOME": os.environ.get("HOME", "/root"),
        "VALIDATE_PATH": f"{dir_a}:{dir_b}",
    }
    result = subprocess.run(
        [just_binary, "-f", str(JUSTFILE), "validate-path-duplicates"],
        env=env,
        capture_output=True,
        text=True,
        check=False,
        encoding="utf-8",
        errors="replace",
    )
    combined = result.stdout + result.stderr
    assert result.returncode == 2, (
        f"expected exit 2 on a real duplicate, got {result.returncode}.\n"
        f"stdout:\n{result.stdout}\nstderr:\n{result.stderr}"
    )
    assert "dupcmd" in combined, f"expected duplicate name in output:\n{combined}"


def test_vite_plus_fallback_bin_shadow_is_structural(
    just_binary: str, tmp_path: Path
) -> None:
    """vite-plus appends ~/.vite-plus/fallback-bin to the END of PATH on
    purpose, so mise (earlier) always wins. Its bun/pnpm/yarn shims shadowed
    by mise are expected, like ~/.vite-plus/bin, and must not be flagged."""
    home = tmp_path / "home"
    mise_bin = home / ".local/share/mise/installs/tool/1.0/bin"
    fallback = home / ".vite-plus/fallback-bin"
    for d in (mise_bin, fallback):
        d.mkdir(parents=True)
        exe = d / "dupcmd"
        exe.write_text("#!/bin/sh\n", encoding="utf-8")
        exe.chmod(0o755)
    env = {
        "PATH": f"{bash_path(Path(just_binary).parent)}:/usr/bin:/bin:/usr/local/bin",
        "HOME": str(home),
        "VALIDATE_PATH": f"{mise_bin}:{fallback}",
    }
    result = subprocess.run(
        [just_binary, "-f", str(JUSTFILE), "validate-path-duplicates"],
        env=env,
        capture_output=True,
        text=True,
        check=False,
        encoding="utf-8",
        errors="replace",
    )
    assert result.returncode == 0, (
        f"fallback-bin shadow must be structural, got {result.returncode}.\n"
        f"stdout:\n{result.stdout}\nstderr:\n{result.stderr}"
    )


def test_pi_agent_bin_shadow_is_structural(
    just_binary: str, tmp_path: Path
) -> None:
    """The pi coding agent vendors fd/rg into ~/.pi/agent/bin and prepends it
    to the PATH of every process it spawns. Seen live 2026-12-07: doctor run
    from inside a pi session flagged fd and rg as user-actionable duplicates
    against mise, while a clean login shell had no duplicate at all. A managed
    single-owner dir that intentionally lives on PATH, like ~/.grok/bin, must
    not be flagged."""
    home = tmp_path / "home"
    mise_bin = home / ".local/share/mise/installs/fd/10.5.2/.mise-bins"
    pi_bin = home / ".pi/agent/bin"
    for d in (mise_bin, pi_bin):
        d.mkdir(parents=True)
        exe = d / "dupcmd"
        exe.write_text("#!/bin/sh\n", encoding="utf-8")
        exe.chmod(0o755)
    env = {
        "PATH": f"{bash_path(Path(just_binary).parent)}:/usr/bin:/bin:/usr/local/bin",
        "HOME": str(home),
        "VALIDATE_PATH": f"{pi_bin}:{mise_bin}",
    }
    result = subprocess.run(
        [just_binary, "-f", str(JUSTFILE), "validate-path-duplicates"],
        env=env,
        capture_output=True,
        text=True,
        check=False,
        encoding="utf-8",
        errors="replace",
    )
    assert result.returncode == 0, (
        f"pi agent bin shadow must be structural, got {result.returncode}.\n"
        f"stdout:\n{result.stdout}\nstderr:\n{result.stderr}"
    )
