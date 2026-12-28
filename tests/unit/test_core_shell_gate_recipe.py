"""`just core-shell-gate` installs the pinned checker and runs the gate with it.

Stubs stand in for mise, go and uv, so nothing is downloaded or judged here.
"""

from __future__ import annotations

import hashlib
import os
import re
import shutil
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
STUBS = {
    # mise only starts what comes after `--`, and fails without one.
    "mise": 'while [ "$1" != -- ]; do [ $# -gt 0 ] || exit 64; shift; done\n'
    'shift; exec "$@"',
    "go": 'printf "%s" "$*" > "$HOME/go"\n'
    'printf "checker of %s" "$HOME" > "$GOBIN/core-shell-gate"; exit "$INSTALLS"',
    "uv": 'printf "%s\\n" "$*" "$CORE_SHELL_GATE_SHA256" > "$HOME/gate"\n'
    'cat "$CORE_SHELL_GATE" > "$HOME/checker"; exit "$JUDGES"',
}


@pytest.fixture
def run(tmp_path):
    """Run the recipe with the stubs; the exit codes of `go` and the gate vary."""
    just = shutil.which("just")
    if just is None or sys.platform == "win32":
        pytest.skip("needs just, and the recipe is for Unix")
    bin_dir, home = tmp_path / "bin", tmp_path / "home"
    bin_dir.mkdir()
    home.mkdir()
    for name, body in STUBS.items():
        (bin_dir / name).write_text(f"#!/usr/bin/env bash\n{body}\n", encoding="utf-8")
        (bin_dir / name).chmod(0o755)
    path = f"{bin_dir}{os.pathsep}{os.environ['PATH']}"
    recipe = [just, "--justfile", str(ROOT / "justfile"), "core-shell-gate"]

    def run(*args: str, installs: int = 0, judges: int = 0) -> int:
        codes = {"INSTALLS": str(installs), "JUDGES": str(judges)}
        env = {**os.environ, "PATH": path, "HOME": str(home), **codes}
        return subprocess.run(
            [*recipe, *args], cwd=ROOT, env=env, check=False, timeout=60
        ).returncode

    return run


@pytest.mark.parametrize(
    ("args", "mode"), [((), "check-required"), (("check",), "check")]
)
def test_the_gate_gets_the_checker_that_was_just_installed(tmp_path, run, args, mode):
    assert run(*args) == 0

    call, digest = (tmp_path / "home/gate").read_text(encoding="utf-8").splitlines()
    checker = (tmp_path / "home/checker").read_bytes()
    assert call.endswith(f"scripts/cli_boundary.py {mode}")
    assert checker == f"checker of {tmp_path / 'home'}".encode()
    assert digest == hashlib.sha256(checker).hexdigest()


def test_the_checker_comes_from_one_commit(tmp_path, run):
    assert run() == 0

    installed = (tmp_path / "home/go").read_text(encoding="utf-8")
    # A tag, a branch or `latest` could be another checker tomorrow.
    assert re.fullmatch(r"install \S+/core-shell-gate@[0-9a-f]{40}", installed)


def test_a_red_gate_fails_the_recipe(tmp_path, run):
    assert run(judges=1) == 1
    assert (tmp_path / "home/gate").is_file()


def test_no_gate_runs_without_the_pinned_checker(tmp_path, run):
    assert run(installs=3) == 3
    assert not (tmp_path / "home/gate").exists()
