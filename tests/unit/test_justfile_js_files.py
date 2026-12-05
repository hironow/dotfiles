"""Git reports site-relative formatting paths even inside a hook."""

from __future__ import annotations

import os
import re
import shlex
import shutil
import subprocess
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
JUSTFILE = ROOT / "justfile"


@pytest.mark.skipif(
    shutil.which("git") is None, reason="needs git to list tracked files"
)
def test_the_list_holds_inside_a_git_hook() -> None:
    # A git hook runs with GIT_DIR set. `git -C site` then takes site/ as the
    # top of the work tree: paths come back as site/... and `:!vendor/**`
    # matches nothing, so vp got the vendored files (and none it could open).
    # --work-tree=.. keeps the paths relative to site/ either way.
    (js_files,) = re.findall(
        r'^JS_FILES := "(.+)"$', JUSTFILE.read_text(encoding="utf-8"), re.MULTILINE
    )
    git_dir = subprocess.run(
        ["git", "rev-parse", "--absolute-git-dir"],
        cwd=ROOT,
        capture_output=True,
        text=True,
        check=True,
        encoding="utf-8",
        errors="replace",
    ).stdout.strip()
    command = [
        "git",
        "-C",
        "site",
        "--work-tree=..",
        "ls-files",
        "--",
        *shlex.split(js_files),
    ]
    for env in ({}, {"GIT_DIR": git_dir}):
        listed = subprocess.run(
            command,
            cwd=ROOT,
            env={**os.environ, **env},
            capture_output=True,
            text=True,
            check=True,
            encoding="utf-8",
            errors="replace",
        ).stdout.split()
        assert listed == ["copy.js"], (env, listed[:5])
