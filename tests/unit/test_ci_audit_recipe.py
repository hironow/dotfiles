"""What `just ci-audit` hands to the audit when it is called without a choice.

Every change lands through the commit queue, whose workflow calls the checks as
jobs of its own run (ADR-0105). An audit of the check workflows by name would
measure only their runs after the land.
"""

from __future__ import annotations

import itertools
import os
import shutil
import stat
import subprocess
import sys
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]


def _run_recipe(tmp_path: Path, *args: str) -> list[str]:
    """The argv the recipe hands to `go run . jobs`, with stub gh and mise."""
    just, bash = shutil.which("just"), shutil.which("bash")
    if just is None or bash is None or sys.platform == "win32":
        pytest.skip("needs just and a Unix bash")
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    stubs = {
        "gh": "echo o/r\n",
        # one argument per line, so the test sees the argv as given
        "mise": 'printf "%s\\n" "$@"\n',
    }
    for name, body in stubs.items():
        stub = bin_dir / name
        stub.write_text(f"#!/usr/bin/env bash\n{body}", encoding="utf-8", newline="\n")
        stub.chmod(stub.stat().st_mode | stat.S_IXUSR)
    result = subprocess.run(
        [just, "--justfile", str(ROOT / "justfile"), "ci-audit", *args],
        cwd=ROOT,
        env={**os.environ, "PATH": f"{bin_dir}{os.pathsep}{os.environ['PATH']}"},
        capture_output=True,
        text=True,
        encoding="utf-8",
        errors="replace",
        check=True,
    )
    lines = result.stdout.splitlines()
    return lines[lines.index("jobs") + 1 :]


@pytest.mark.parametrize(
    "args",
    [(), ("shellcheck.yaml",), ("--runs", "5", "unit-test.yaml")],
)
def test_every_flag_comes_before_the_first_workflow(tmp_path: Path, args) -> None:
    # Go's flag package stops at the first argument that is not a flag: a
    # default flag after a workflow name was read as a workflow (HTTP 404).
    argv = _run_recipe(tmp_path, *args)
    first_workflow = next(i for i, a in enumerate(argv) if a.endswith(".yaml"))
    assert all(not a.startswith("--") for a in argv[first_workflow:]), argv
    assert "--recipe-step" in argv[:first_workflow]


def test_the_default_reads_the_queue_and_what_runs_after_a_land(tmp_path: Path) -> None:
    argv = _run_recipe(tmp_path)
    workflows = [a for a in argv if a.endswith(".yaml")]
    assert workflows == ["tbd-queue.yaml", "tbd-trunk.yaml"]


def test_the_extras_job_has_its_steps_named_in_the_queue_too(tmp_path: Path) -> None:
    # A called job's name starts with the name of the job that calls it.
    argv = _run_recipe(tmp_path)
    named = [
        value.split("=", 1)
        for flag, value in itertools.pairwise(argv)
        if flag == "--recipe-step"
    ]
    steps: dict[str, list[str]] = {}
    for job, step in named:
        steps.setdefault(job, []).append(step)
    real_go = "Agent-hook's real Go tests, with the module's Go"
    expected = {
        "unit extras (Python 3.14 corpora, real Go)": [
            "Command guard, payload, and tool-hooks corpora on Python 3.14",
            real_go,
        ],
        "unit extras (real Go)": [real_go],
    }
    assert steps == {
        prefix + job: recipes
        for job, recipes in expected.items()
        for prefix in ("", "unit-test / ")
    }
