"""The dump host-alias failure path: the resolver's messages.

2026-12-07: on a machine with ``dump/.host`` unset and several recorded hosts,
``just add-scoop`` failed with a message that named only ``add-brew`` and
printed the host list as ``harness,macbook windows`` -- GNU paste rotates a
multi-character delimiter list (`,` then ` `) instead of joining with ``,
``. These tests pin the fixed messages.

The resolver runs through :mod:`_bash_hook` (Windows-safe staging) with
``DOTFILES_DUMP_DIR`` -- the test seam dump_host.sh itself documents. What the
doctor makes of an unresolvable alias is a Go test now
(tools/doctor/internal/machine).
"""

from __future__ import annotations

import os
import re
import shutil
import subprocess
from pathlib import Path

from _bash_hook import run_bash

ROOT = Path(__file__).resolve().parents[2]

SCRIPT = ROOT / "scripts" / "dump_host.sh"

HOSTS = ("harness", "macbook", "windows")



def _dump(
    tmp_path: Path,
    hosts: tuple[str, ...] = HOSTS,
    host_file: str | None = None,
) -> str:
    """Create a temp dump root; return it as a POSIX-style path (MSYS-safe)."""
    dump = tmp_path / "dump"
    dump.mkdir()
    for host in hosts:
        (dump / host).mkdir()
    if host_file is not None:
        (dump / ".host").write_text(host_file, encoding="utf-8")
    return str(dump).replace("\\", "/")


def _resolve(
    tmp_path: Path,
    dump_dir: str,
    *args: str,
) -> subprocess.CompletedProcess[str]:
    return run_bash(
        SCRIPT,
        "resolve-restore",
        *args,
        cwd=tmp_path,
        env=dict(os.environ, DOTFILES_DUMP_DIR=dump_dir),
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=False,
    )


# --- the resolver -----------------------------------------------------------


def test_a_lone_host_dir_resolves_without_any_alias(tmp_path: Path) -> None:
    result = _resolve(tmp_path, _dump(tmp_path, hosts=("solo",)))
    assert result.returncode == 0, result.stderr
    assert result.stdout == "solo\n"


def test_multi_host_failure_names_every_restore_recipe(tmp_path: Path) -> None:
    result = _resolve(tmp_path, _dump(tmp_path))
    assert result.returncode == 1
    # The message must not single out one recipe: add-scoop, add-brew and
    # add-gcloud all fail this way, and only the caller knew which one ran.
    assert "just add-scoop|add-brew|add-gcloud <host>" in result.stderr
    assert "just add-brew <host>" not in result.stderr


def test_multi_host_failure_lists_hosts_without_paste_rotation(tmp_path: Path) -> None:
    result = _resolve(tmp_path, _dump(tmp_path))
    # The old `paste -sd', '` rotated the delimiter list and printed
    # "harness,macbook windows"; a single-char delimiter cannot rotate.
    assert "harness,macbook,windows" in result.stderr
    assert "macbook windows" not in result.stderr


def test_dump_host_file_wins_over_the_lone_host_dir(tmp_path: Path) -> None:
    # resolve-restore also requires dump/<host> to exist (you can only restore
    # from a recorded host), so windows must be a real host dir here.
    result = _resolve(
        tmp_path,
        _dump(tmp_path, hosts=("solo", "windows"), host_file="windows\n"),
    )
    assert result.returncode == 0, result.stderr
    assert result.stdout == "windows\n"


def test_dotfiles_host_env_wins_over_the_dump_host_file(tmp_path: Path) -> None:
    dump_dir = _dump(tmp_path, host_file="macbook\n")
    result = run_bash(
        SCRIPT,
        "resolve-restore",
        cwd=tmp_path,
        env=dict(os.environ, DOTFILES_DUMP_DIR=dump_dir, DOTFILES_HOST="windows"),
        capture_output=True,
        text=True,
        encoding="utf-8",
        check=False,
    )
    assert result.returncode == 0, result.stderr
    assert result.stdout == "windows\n"


def test_an_explicit_host_argument_resolves(tmp_path: Path) -> None:
    result = _resolve(tmp_path, _dump(tmp_path), "windows")
    assert result.returncode == 0, result.stderr
    assert result.stdout == "windows\n"


def test_an_unknown_host_argument_reports_the_available_hosts(tmp_path: Path) -> None:
    result = _resolve(tmp_path, _dump(tmp_path), "nope")
    assert result.returncode == 1
    assert "available: harness,macbook,windows" in result.stderr
